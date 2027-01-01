// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/jksmth/fyaml/v2/internal/include"
	"github.com/jksmth/fyaml/v2/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// parseYAMLFile reads and parses a YAML file, applying includes and boolean conversion.
// For multi-document files, all documents are merged into a single result.
// Canonical mode resolves each document first, so << is applied before that merge.
// Returns the root yaml.Node, or nil if the file is empty/not YAML.
func (n *Node) parseYAMLFile(opts *Options) (*yaml.Node, error) {
	if n.Info.IsDir() || !isYaml(n.Info) {
		return nil, nil
	}

	opts.log().Debugf("Processing: %s", n.FullPath)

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
	if opts != nil && !opts.canonical() {
		if origins := opts.origins(); origins != nil {
			for _, doc := range documents {
				origins.stamp(doc, origins.nextOrder())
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

	// With folder or global anchors, the plugin resolves aliases against earlier
	// anchors in this document, then the scoped registry. Document scope keeps
	// YAML's own rule and, on an unknown alias, reports when another file
	// defines the name.
	loaderOpts := []yaml.Option{}
	if opts != nil && opts.collectingAnchors && opts.sharedAnchors() {
		// Collection only needs anchor definitions. Unresolved aliases must not
		// stop a file from contributing its anchors, including a later document.
		loaderOpts = append(loaderOpts, yaml.WithPlugin(permissiveAnchors{}))
	} else if opts != nil && opts.sharedAnchors() {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(anchorPluginForFile(opts, n)))
	} else if plugin := anchorHintPlugin(opts, n); plugin != nil {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(plugin))
	}

	// A %YAML 1.x line go-yaml rejects is blanked and the parse is retried.
	versions := documentVersions(buf)
	var documents []*yaml.Node
	dirLog := opts.log()
	if opts != nil && opts.collectingAnchors {
		dirLog = nil
	}
	err = yamldirective.Accept(buf, n.FullPath, dirLog, func(data []byte) error {
		documents = documents[:0]
		loader, err := yaml.NewLoader(bytes.NewReader(data), loaderOpts...)
		if err != nil {
			return err
		}
		docIndex := 0
		for {
			var doc yaml.Node
			if err := loader.Load(&doc); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			ver := documentVersion(versions, docIndex)
			docIndex++
			// Skip documents with no content. A null scalar (an explicit empty
			// document, for example) still has content and is rejected later as a non-map.
			if len(doc.Content) == 0 {
				continue
			}
			content := doc.Content[0]
			if opts != nil && opts.anchorDocs != nil {
				opts.anchorDocs[content] = docIndex - 1
			}
			warn := opts == nil || !opts.collectingAnchors
			applyYAMLVersion(content, n.packRelPath(opts), ver, opts, warn)
			if opts != nil && opts.honorYAML11(ver) {
				opts.log().Debugf("%s document %d read as YAML 1.1", n.FullPath, docIndex)
			}
			// Keep all user documents (supports multi-document files).
			// mergeDocuments validates that all documents are mappings.
			documents = append(documents, content)
		}
	})
	if err != nil {
		return nil, formatYAMLError(err, n.FullPath, n.packRelPath(opts))
	}
	for _, doc := range documents {
		if err := recordTags(doc, n.packRelPath(opts), opts); err != nil {
			return nil, err
		}
	}
	return documents, nil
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
		if opts.collectingAnchors && opts.sharedAnchors() {
			loadOpts = append(loadOpts, yaml.WithPlugin(permissiveAnchors{}))
		} else if opts.sharedAnchors() {
			loadOpts = append(loadOpts, yaml.WithPlugin(anchorPluginForFile(opts, n)))
		}
		included := func(node *yaml.Node, file, siteAnchor string) error {
			if err := recordTags(node, file, opts); err != nil {
				return err
			}
			// An anchor written on the !include belongs to the file that wrote it,
			// not to the included fragment.
			if siteAnchor != "" {
				if origins := opts.origins(); origins != nil {
					origins.files[node] = n.packRelPath(opts)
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
			warn := opts == nil || !opts.collectingAnchors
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
		if opts.anchorDocs != nil && doc.Content[0] != docNode {
			if idx, ok := opts.anchorDocs[docNode]; ok {
				opts.anchorDocs[doc.Content[0]] = idx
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
	canonical := opts.canonical()

	// Validate and merge all documents in a single loop
	merged := documents[0]
	for i, doc := range documents {
		if doc.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("expected map for document %d, got %v in %s", i+1, doc.Kind, n.FullPath)
		}
		if canonical {
			resolved, err := resolveNode(doc, opts.origins())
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
func yaml11Bool(s string) (value, ok bool) {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON":
		return true, true
	case "n", "N", "no", "No", "NO", "off", "Off", "OFF":
		return false, true
	}
	return false, false
}

// formatYAMLError formats a yaml error with position information if available.
// Unknown-anchor errors are not syntax errors: they keep a located
// `unknown anchor "name"` message and drop the YAML/JSON syntax prefix.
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
