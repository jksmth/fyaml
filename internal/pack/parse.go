package pack

import (
	"errors"
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/include"
	"go.yaml.in/yaml/v4"
	"path/filepath"
	"strings"
)

// parseYAMLFile reads and parses a YAML file, applying includes and boolean conversion.
// For multi-document files, all documents are merged into a single result.
// Canonical mode resolves each document first, so << is applied before that merge.
// Returns the root yaml.Node, or nil if the file is empty/not YAML.
func (n *Node) parseYAMLFile(opts *Options) (*yaml.Node, error) {
	if n.Info.IsDir() || !isYaml(n.Info) {
		return nil, nil
	}

	opts.Log().Debugf("Processing: %s", n.FullPath)

	documents, err := n.decodeYAMLDocuments(opts)
	if err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}

	documents, err = n.processIncludesForDocuments(documents, opts)
	if err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}

	// Preserve mode keeps <<, so each document needs an order before maps merge.
	// Canonical mode rejects duplicate keys while resolving each document.
	// Preserve mode keeps the authored tree, so it applies the same text rule here.
	if opts != nil && !opts.Canonical() {
		if origins := opts.Origins(); origins != nil {
			for _, doc := range documents {
				origins.Stamp(doc, origins.NextOrder())
			}
		}
		for _, doc := range documents {
			if err := rejectDuplicateKeys(doc, n.FullPath, n.packRelPath(opts)); err != nil {
				return nil, err
			}
		}
	}

	root, err := n.mergeDocuments(documents, opts)
	if err != nil {
		return nil, err
	}
	return root, nil
}

// prepareYAMLBuffer reads the file bytes to parse.
// Cross-file anchors are supplied by the alias-data plugin.
func (n *Node) prepareYAMLBuffer(opts *Options) ([]byte, error) {
	return n.readPackFile(opts)
}

// decodeYAMLDocuments reads and decodes all YAML documents from the file.
// Returns a slice of document content nodes (one per document).
func (n *Node) decodeYAMLDocuments(opts *Options) ([]*yaml.Node, error) {
	buf, err := n.prepareYAMLBuffer(opts)
	if err != nil {
		return nil, err
	}
	buf = normalizeNewlines(buf)

	// With folder or global anchors, the plugin resolves aliases against earlier
	// anchors in this document, then the scoped registry. Document scope keeps
	// YAML's own rule and, on an unknown alias, reports when another file
	// defines the name.
	loaderOpts := []yaml.Option{}
	if opts != nil && opts.CollectingAnchors && opts.SharedAnchors() {
		// Collection only needs anchor definitions. Unresolved aliases must not
		// stop a file from contributing its anchors, including a later document.
		loaderOpts = append(loaderOpts, yaml.WithPlugin(permissiveAnchors{}))
	} else if opts != nil && opts.SharedAnchors() {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(AnchorPluginForFile(opts, n)))
	} else if plugin := AnchorHintPlugin(opts, n); plugin != nil {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(plugin))
	}

	dirLog := opts.Log()
	if opts != nil && opts.CollectingAnchors {
		dirLog = nil
	}
	warn := opts == nil || !opts.CollectingAnchors
	return decodeYAMLBytes(buf, n.FullPath, n.packRelPath(opts), opts, loaderOpts, dirLog, warn, true)
}

// processIncludesForDocuments processes includes for each document.
// Returns a new slice with only non-empty documents after processing.
func (n *Node) processIncludesForDocuments(documents []*yaml.Node, opts *Options) ([]*yaml.Node, error) {
	if opts == nil || !opts.EnableIncludes {
		if opts != nil {
			rel := n.packRelPath(opts)
			for _, doc := range documents {
				warnDisabledIncludes(doc, rel, opts)
			}
		}
		return documents, nil
	}

	baseDir := filepath.Dir(n.FullPath)
	var validDocuments []*yaml.Node

	for i, docNode := range documents {
		// Wrap in a document node for ProcessIncludes
		doc := &yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{docNode},
		}
		relBase := opts.Chroot
		if opts.PackDir != "" {
			relBase = opts.PackDir
		}
		// The file being packed starts the include chain, so a self-include
		// is caught on the first hop instead of recursing.
		// Included fragments use the same anchor plugin as packed files, so an
		// alias in a file reached only via !include resolves against the tree
		// anchor table when anchors are enabled (#135).
		var loadOpts []yaml.Option
		if opts.CollectingAnchors && opts.SharedAnchors() {
			loadOpts = append(loadOpts, yaml.WithPlugin(permissiveAnchors{}))
		} else if opts.SharedAnchors() {
			loadOpts = append(loadOpts, yaml.WithPlugin(AnchorPluginForFile(opts, n)))
		}
		included := func(node *yaml.Node, file, siteAnchor string) error {
			if err := recordTags(node, file, opts); err != nil {
				return err
			}
			// An anchor written on the !include belongs to the file that wrote it,
			// not to the included fragment.
			if siteAnchor != "" {
				if origins := opts.Origins(); origins != nil {
					origins.Files[node] = n.packRelPath(opts)
				}
			}
			return nil
		}
		applyIncluded := func(node *yaml.Node, absPath string, data []byte) error {
			rel := absPath
			if opts != nil {
				if r, relErr := filepath.Rel(n.packDirectory(opts), absPath); relErr == nil {
					rel = filepath.ToSlash(r)
				}
			}
			versions := documentVersions(data)
			warn := opts == nil || !opts.CollectingAnchors
			applyYAMLVersion(node, rel, documentVersion(versions, 0), opts, warn)
			return nil
		}
		if err := include.ProcessIncludesInFileWithApply(doc, n.FullPath, baseDir, opts.Chroot, relBase, included, applyIncluded, loadOpts...); err != nil {
			return nil, fmt.Errorf("failed to process includes in document %d of %s: %w", i+1, n.FullPath, err)
		}
		if len(doc.Content) == 0 {
			// Document became empty after includes, skip it
			continue
		}
		if opts.AnchorDocs != nil && doc.Content[0] != docNode {
			if idx, ok := opts.AnchorDocs[docNode]; ok {
				opts.AnchorDocs[doc.Content[0]] = idx
			}
		}
		validDocuments = append(validDocuments, doc.Content[0])
	}

	return validDocuments, nil
}

// mergeDocuments merges multiple documents into a single node.
// Returns the merged node, or the single document if only one exists.
// Returns an error if any document is not a map.
//
// Canonical mode resolves << in each document before the documents are merged,
// so a later document's merge cannot replace an earlier one. That is the same
// result as packing each document as its own file. Preserve mode keeps << and
// combines the merge keys when the maps are merged.
func (n *Node) mergeDocuments(documents []*yaml.Node, opts *Options) (*yaml.Node, error) {
	if len(documents) == 0 {
		return nil, nil
	}

	id := keyValue
	canonical := opts.Canonical()

	// Validate and merge all documents in a single loop
	merged := documents[0]
	for i, doc := range documents {
		if doc.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("expected map for document %d, got %v in %s", i+1, doc.Kind, n.FullPath)
		}
		if canonical {
			resolved, err := resolveNode(doc, opts.Origins())
			if err != nil {
				return nil, formatYAMLError(err, n.FullPath, n.packRelPath(opts))
			}
			doc = resolved
			if i == 0 {
				merged = resolved
			}
		}
		if i > 0 {
			mergeMapping(merged, doc, opts, id)
		}
	}

	return merged, nil
}

// yaml11Bool reports whether s is a boolean that only YAML 1.1 recognizes, and its value.
func formatYAMLError(err error, filePath, anchorPath string) error {
	if err == nil {
		return nil
	}

	// LoadErrors first: LoadErrors.As can match *ConstructError, so *LoadErrors
	// would otherwise be handled as a single LoadError.
	var loadErrors *yaml.LoadErrors
	if errors.As(err, &loadErrors) {
		var errMsgs []string
		for _, e := range loadErrors.Errors {
			if e.Mark.Line > 0 || e.Mark.Column > 0 {
				errMsgs = append(errMsgs, fmt.Sprintf("  line %d:%d: %v",
					e.Mark.Line, e.Mark.Column, e.Message))
			} else {
				errMsgs = append(errMsgs, fmt.Sprintf("  %v", e.Message))
			}
		}
		return fmt.Errorf("YAML/JSON type errors in %s:\n%s",
			filePath, strings.Join(errMsgs, "\n"))
	}

	// LoadError: single syntax/construct error with position
	var loadErr *yaml.LoadError
	if errors.As(err, &loadErr) {
		loc := anchorPath
		if loc == "" {
			loc = filePath
		}
		if msg, ok := formatAmbiguousAnchor(loadErr.Message, loc, loadErr.Mark.Line, loadErr.Mark.Column); ok {
			return errors.New(msg)
		}
		if msg, ok := formatUnknownAnchor(loadErr.Message, loc, loadErr.Mark.Line, loadErr.Mark.Column); ok {
			return errors.New(msg)
		}
		return fmt.Errorf("YAML/JSON syntax error in %s:%d:%d: %s",
			filePath, loadErr.Mark.Line, loadErr.Mark.Column, loadErr.Message)
	}

	// Fallback to generic error with file path
	return fmt.Errorf("failed to parse YAML/JSON in %s: %w", filePath, err)
}

// formatUnknownAnchor rewrites an unknown-anchor message to double quotes and
// a file:line:col location. ok is false when msg is not an unknown-anchor error.
func formatUnknownAnchor(msg, file string, line, col int) (string, bool) {
	name, tail, ok := splitUnknownAnchor(msg)
	if !ok {
		return "", false
	}
	if strings.HasPrefix(tail, " in ") {
		body := strings.TrimPrefix(tail, " in ")
		named, reason, found := strings.Cut(body, ": ")
		if !found {
			named, reason = body, ""
		}
		return unknownAnchorText(name, named, line, col, reason), true
	}
	return unknownAnchorText(name, file, line, col, strings.TrimSpace(tail)), true
}

func splitUnknownAnchor(msg string) (name, tail string, ok bool) {
	const prefix = "unknown anchor "
	if !strings.HasPrefix(msg, prefix) {
		return "", "", false
	}
	rest := msg[len(prefix):]
	if len(rest) < 2 {
		return "", "", false
	}
	quote := rest[0]
	if quote != '\'' && quote != '"' {
		return "", "", false
	}
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return "", "", false
	}
	return rest[1 : 1+end], rest[2+end:], true
}

func unknownAnchorText(name, file string, line, col int, reason string) string {
	loc := file
	if file != "" && line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", file, line, col)
	}
	if loc == "" {
		if reason == "" {
			return fmt.Sprintf("unknown anchor %q", name)
		}
		return fmt.Sprintf("unknown anchor %q: %s", name, reason)
	}
	if reason == "" {
		return fmt.Sprintf("unknown anchor %q in %s", name, loc)
	}
	return fmt.Sprintf("unknown anchor %q in %s: %s", name, loc, reason)
}

func isUnknownAnchorError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown anchor ")
}

func isAnchorLookupError(err error) bool {
	return isUnknownAnchorError(err) || (err != nil && strings.Contains(err.Error(), " is ambiguous:"))
}

// formatAmbiguousAnchor inserts the alias location into an ambiguity error.
// ok is false when msg is not an ambiguity error.
func formatAmbiguousAnchor(msg, file string, line, col int) (string, bool) {
	const prefix = "anchor "
	if !strings.HasPrefix(msg, prefix) || !strings.Contains(msg, " is ambiguous:") {
		return "", false
	}
	rest := msg[len(prefix):]
	if len(rest) < 2 || rest[0] != '"' {
		return "", false
	}
	end := strings.IndexByte(rest[1:], '"')
	if end < 0 {
		return "", false
	}
	name := rest[1 : 1+end]
	tail := rest[2+end:]
	if strings.HasPrefix(tail, " used at ") {
		_, tail, _ = strings.Cut(tail, " is ambiguous:")
		tail = " is ambiguous:" + tail
	}
	loc := file
	if file != "" && line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", file, line, col)
	}
	if loc == "" {
		return fmt.Sprintf("anchor %q%s", name, tail), true
	}
	return fmt.Sprintf("anchor %q used at %s%s", name, loc, tail), true
}

// HasInclude reports whether n contains include syntax that pack would process:
// an !include or !include-text tag, or a scalar with a <<include(path)>> directive.
func HasInclude(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if includeSyntax(n) {
		return true
	}
	for _, child := range n.Content {
		if HasInclude(child) {
			return true
		}
	}
	return false
}

// includeSyntax reports whether n itself is include syntax pack would process.
func includeSyntax(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	switch n.Tag {
	case "!include", "!include-text":
		return true
	}
	return n.Kind == yaml.ScalarNode && include.ContainsIncludeDirective(n.Value)
}

// warnDisabledIncludes logs include syntax that is left untouched because
// includes are disabled (--includes=false). Nodes are not modified, so
// the packed bytes stay the same and the command still exits 0.
//
// A warning is one occurrence: an !include or !include-text tag, or a scalar
// that contains one or more <<include(path)>> directives. That is every scalar
// MaybeIncludeFile would rewrite when the flag is on.
func warnDisabledIncludes(n *yaml.Node, file string, opts *Options) {
	if n == nil || opts == nil {
		return
	}
	if includeSyntax(n) {
		switch n.Tag {
		case "!include", "!include-text":
			opts.Log().Warnf("%s at %s requires --includes to process it", n.Tag, nodeAt(file, n))
		default:
			opts.Log().Warnf("<<include()>> at %s requires --includes to process it", nodeAt(file, n))
		}
	}
	for _, child := range n.Content {
		warnDisabledIncludes(child, file, opts)
	}
}

func nodeAt(file string, n *yaml.Node) string {
	if n != nil && n.Line > 0 {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return file
}
