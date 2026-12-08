package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/internal/filetree"
	"github.com/jksmth/fyaml/internal/logger"
	"github.com/jksmth/fyaml/internal/yamldirective"
)

type splitSegment struct {
	key      string
	wildcard bool
}

type unpackEntry struct {
	keyNode  *yaml.Node
	valNode  *yaml.Node
	fileNode *yaml.Node     // non-nil when written as a leaf file <key><ext>
	dirNode  *unpackDirNode // non-nil when written as a directory <key>/
}

type unpackDirNode struct {
	relDir       string // forward-slash relative path from unpack root ("" for root)
	pathLabel    string // dotted path ("(root)" for root)
	origKeys     []string
	kept         []*yaml.Node // alternating key, val nodes for @<ext>
	entries      []*unpackEntry
	rootComments *yaml.Node // optional HeadComment/FootComment from root mapping
}

// Unpack splits a single YAML file into an FYAML directory tree that Pack
// renders back to the same document.
func Unpack(ctx context.Context, opts UnpackOptions) (*UnpackResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if strings.TrimSpace(opts.File) == "" {
		return nil, fmt.Errorf("%w", ErrFileRequired)
	}
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, fmt.Errorf("%w", ErrDirectoryRequired)
	}
	if opts.Indent == 0 {
		opts.Indent = 2
	}
	if opts.Indent < 1 {
		return nil, fmt.Errorf("%w: %d (must be positive)", ErrInvalidIndent, opts.Indent)
	}
	if _, err := ParseQuotePreference(opts.QuotePreference); err != nil {
		return nil, err
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	patterns, err := parseSplitPaths(opts.Split)
	if err != nil {
		return nil, err
	}

	if err := checkDestination(opts.Dir, opts.DryRun, opts.Force); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(opts.File)
	if err != nil {
		return nil, fmt.Errorf("failed to read input file: %w", err)
	}

	rootNode, err := decodeSingleYAMLDocument(raw, opts.File, log)
	if err != nil {
		return nil, err
	}

	ext := outputExtension(opts.File)
	styleOpts := &filetree.Options{
		Mode:             filetree.ModePreserve,
		Indent:           opts.Indent,
		CompactSeqIndent: opts.CompactSeqIndent,
		QuotePreference:  opts.QuotePreference,
		Logger:           log,
	}

	result := &UnpackResult{
		Files:      []string{},
		SplitPaths: []string{},
		Kept:       []UnpackKept{},
		Reordered:  []string{},
	}

	plannedFiles := make(map[string][]byte)
	var rootPlan *unpackDirNode
	var expectedNode *yaml.Node

	if rootNode == nil {
		atName := "@" + ext
		plannedFiles[atName] = []byte{}
		result.Files = append(result.Files, atName)
	} else {
		rootPlan = planDirSplit(rootNode, nil, "", ext, patterns, false, result)
		if err := renderDirFiles(rootPlan, ext, styleOpts, plannedFiles, &result.Files); err != nil {
			return nil, fmt.Errorf("failed to render unpacked files: %w", err)
		}

		sort.Strings(result.Files)
		result.NeedsEnableAnchors = detectCrossFileAnchors(plannedFiles, log)

		expectedNode = buildExpectedNode(rootNode, rootPlan, ext, result)
	}

	if err := runUnpackSelfCheck(ctx, rootNode, expectedNode, plannedFiles, result, opts, styleOpts); err != nil {
		return nil, err
	}

	if !opts.DryRun {
		if err := writeUnpackFiles(opts.Dir, plannedFiles); err != nil {
			return nil, err
		}
	}

	result.Summary = formatUnpackSummary(result, opts)
	return result, nil
}

func checkDestination(dir string, dryRun, force bool) error {
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to inspect destination directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %q exists and is not a directory", dir)
	}
	if dryRun || force {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read destination directory: %w", err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("%w: %s (use --force to overwrite)", ErrDestinationNotEmpty, dir)
	}
	return nil
}

func outputExtension(filePath string) string {
	if strings.EqualFold(filepath.Ext(filePath), ".yaml") {
		return ".yaml"
	}
	return ".yml"
}

func decodeSingleYAMLDocument(data []byte, filePath string, log logger.Logger) (*yaml.Node, error) {
	var docs []*yaml.Node
	err := yamldirective.Accept(data, filePath, log, func(cleaned []byte) error {
		docs = docs[:0]
		loader, err := yaml.NewLoader(bytes.NewReader(cleaned))
		if err != nil {
			return err
		}
		for {
			var doc yaml.Node
			if err := loader.Load(&doc); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			if len(doc.Content) == 0 {
				continue
			}
			docs = append(docs, doc.Content[0])
		}
	})
	if err != nil {
		return nil, fmt.Errorf("failed to parse YAML input %s: %w", filePath, err)
	}
	if len(docs) == 0 {
		return nil, nil
	}
	if len(docs) > 1 {
		return nil, fmt.Errorf("multi-document input is not supported (%d documents in %s)", len(docs), filePath)
	}
	if docs[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("top-level document must be a map, got %v in %s", docs[0].Kind, filePath)
	}
	return docs[0], nil
}

func parseSplitPaths(rawPaths []string) ([][]splitSegment, error) {
	if len(rawPaths) == 0 {
		return nil, nil
	}
	parsed := make([][]splitSegment, 0, len(rawPaths))
	for _, raw := range rawPaths {
		segs, err := parseSplitPath(raw)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, segs)
	}
	return parsed, nil
}

func parseSplitPath(raw string) ([]splitSegment, error) {
	if raw == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}

	var segs []splitSegment
	i := 0
	for i < len(raw) {
		switch {
		case raw[i] == '.':
			return nil, fmt.Errorf("%w: unexpected '.' in %q", ErrInvalidSplitPath, raw)
		case raw[i] == '[':
			seg, next, err := parseBracketSegment(raw, i)
			if err != nil {
				return nil, err
			}
			segs = append(segs, seg)
			i = next
			if i < len(raw) {
				if raw[i] == '.' {
					i++
					if i == len(raw) {
						return nil, fmt.Errorf("%w: trailing '.' in %q", ErrInvalidSplitPath, raw)
					}
				} else if raw[i] != '[' {
					return nil, fmt.Errorf("%w: expected '.' after ']' in %q", ErrInvalidSplitPath, raw)
				}
			}
		default:
			start := i
			for i < len(raw) && raw[i] != '.' && raw[i] != '[' && raw[i] != ']' {
				i++
			}
			if i < len(raw) && raw[i] == ']' {
				return nil, fmt.Errorf("%w: unmatched ']' in %q", ErrInvalidSplitPath, raw)
			}
			tok := raw[start:i]
			if tok == "" {
				return nil, fmt.Errorf("%w: empty segment in %q", ErrInvalidSplitPath, raw)
			}
			if tok == "**" {
				return nil, fmt.Errorf("%w: recursive wildcard '**' is not supported in %q", ErrInvalidSplitPath, raw)
			}
			if strings.Contains(tok, "*") && tok != "*" {
				return nil, fmt.Errorf("%w: wildcard '*' must be an entire segment in %q", ErrInvalidSplitPath, raw)
			}
			if tok == "*" {
				segs = append(segs, splitSegment{wildcard: true})
			} else {
				segs = append(segs, splitSegment{key: tok})
			}
			if i < len(raw) && raw[i] == '.' {
				i++
				if i == len(raw) {
					return nil, fmt.Errorf("%w: trailing '.' in %q", ErrInvalidSplitPath, raw)
				}
			}
		}
	}

	if len(segs) == 0 {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	return segs, nil
}

func parseBracketSegment(raw string, start int) (splitSegment, int, error) {
	// start points to '['
	if start+1 >= len(raw) {
		return splitSegment{}, 0, fmt.Errorf("%w: unclosed '[' in %q", ErrInvalidSplitPath, raw)
	}
	quote := raw[start+1]
	if quote != '"' && quote != '\'' {
		// Unquoted brackets (e.g. items[], groups[name], rules[labels.severity]) are v2 list syntax.
		if closeIdx := strings.IndexByte(raw[start+1:], ']'); closeIdx >= 0 {
			return splitSegment{}, 0, fmt.Errorf("%w (%s)", ErrListSplittingUnsupported, raw)
		}
		return splitSegment{}, 0, fmt.Errorf("%w: unclosed '[' in %q", ErrInvalidSplitPath, raw)
	}

	var b strings.Builder
	i := start + 2
	closedQuote := false
	for i < len(raw) {
		c := raw[i]
		if c == '\\' && quote == '"' && i+1 < len(raw) {
			b.WriteByte(raw[i+1])
			i += 2
			continue
		}
		if c == quote {
			closedQuote = true
			i++
			break
		}
		b.WriteByte(c)
		i++
	}
	if !closedQuote || i >= len(raw) || raw[i] != ']' {
		return splitSegment{}, 0, fmt.Errorf("%w: expected closing quote and ']' in %q", ErrInvalidSplitPath, raw)
	}
	key := b.String()
	if key == "" {
		return splitSegment{}, 0, fmt.Errorf("%w: empty quoted key in %q", ErrInvalidSplitPath, raw)
	}
	return splitSegment{key: key}, i + 1, nil
}

func planDirSplit(mapping *yaml.Node, pathParts []string, relDir, ext string, patterns [][]splitSegment, leafOnly bool, res *UnpackResult) *unpackDirNode {
	depth := len(pathParts)
	label := "(root)"
	if depth > 0 {
		label = joinDottedPath(pathParts)
	}

	dirPlan := &unpackDirNode{
		relDir:       relDir,
		pathLabel:    label,
		rootComments: mapping,
	}

	seenLower := make(map[string]bool)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		kNode := mapping.Content[i]
		vNode := mapping.Content[i+1]
		kName := kNode.Value
		dirPlan.origKeys = append(dirPlan.origKeys, kName)

		childParts := append(append([]string(nil), pathParts...), kName)
		childLabel := joinDottedPath(childParts)

		var endsHere, continues bool
		if leafOnly {
			endsHere = true
		} else {
			endsHere, continues = matchSplitIntent(pathParts, kName, patterns)
		}
		if !endsHere && !continues {
			reason := keepReasonForUntargeted(vNode)
			dirPlan.kept = append(dirPlan.kept, kNode, vNode)
			res.Kept = append(res.Kept, UnpackKept{Path: childLabel, Reason: reason})
			continue
		}

		// Determine if this entry must become a directory (versus leaf file).
		// At root (depth == 0), regular files merge into root, so a split key must be a directory.
		mustBeDir := depth == 0 || continues

		if reason := checkEntrySplittable(kNode, vNode, mustBeDir, seenLower); reason != "" {
			dirPlan.kept = append(dirPlan.kept, kNode, vNode)
			res.Kept = append(res.Kept, UnpackKept{Path: childLabel, Reason: reason})
			continue
		}

		if continues {
			// Recurse into subdirectory.
			childRel := joinRelPath(relDir, kName)
			subPlan := planDirSplit(vNode, childParts, childRel, ext, patterns, false, res)
			if len(subPlan.entries) == 0 {
				// Subdirectory produced no split children (only @ file).
				if depth == 0 {
					dirPlan.kept = append(dirPlan.kept, kNode, vNode)
					res.Kept = append(res.Kept, UnpackKept{Path: childLabel, Reason: "no splittable child maps"})
					continue
				}
				// Inside an already-split parent directory, collapse to a leaf file <key><ext>.
				seenLower[strings.ToLower(kName)] = true
				dirPlan.entries = append(dirPlan.entries, &unpackEntry{
					keyNode:  kNode,
					valNode:  vNode,
					fileNode: vNode,
				})
				res.SplitPaths = append(res.SplitPaths, childLabel)
				continue
			}
			seenLower[strings.ToLower(kName)] = true
			dirPlan.entries = append(dirPlan.entries, &unpackEntry{
				keyNode: kNode,
				valNode: vNode,
				dirNode: subPlan,
			})
			res.SplitPaths = append(res.SplitPaths, childLabel)
			continue
		}

		// endsHere == true
		if depth == 0 {
			// Root key: must become directory whose direct children are leaf files.
			childRel := joinRelPath(relDir, kName)
			subPlan := planDirSplit(vNode, childParts, childRel, ext, patterns, true, res)
			if len(subPlan.entries) == 0 {
				dirPlan.kept = append(dirPlan.kept, kNode, vNode)
				res.Kept = append(res.Kept, UnpackKept{Path: childLabel, Reason: "no map children to split"})
				continue
			}
			seenLower[strings.ToLower(kName)] = true
			dirPlan.entries = append(dirPlan.entries, &unpackEntry{
				keyNode: kNode,
				valNode: vNode,
				dirNode: subPlan,
			})
			res.SplitPaths = append(res.SplitPaths, childLabel)
			continue
		}

		// depth >= 1 and endsHere:
		// If leafOnly is false and explicit --split targeted this key (e.g. --split 'jobs.*'),
		// split its child maps one level into leaf files if any exist; otherwise write <key><ext>.
		if !leafOnly && len(patterns) > 0 && filepath.Ext(kName) == "" && hasSplittableChildMap(vNode) {
			childRel := joinRelPath(relDir, kName)
			subPlan := planDirSplit(vNode, childParts, childRel, ext, patterns, true, res)
			if len(subPlan.entries) > 0 {
				seenLower[strings.ToLower(kName)] = true
				dirPlan.entries = append(dirPlan.entries, &unpackEntry{
					keyNode: kNode,
					valNode: vNode,
					dirNode: subPlan,
				})
				res.SplitPaths = append(res.SplitPaths, childLabel)
				continue
			}
		}

		seenLower[strings.ToLower(kName)] = true
		dirPlan.entries = append(dirPlan.entries, &unpackEntry{
			keyNode:  kNode,
			valNode:  vNode,
			fileNode: vNode,
		})
		res.SplitPaths = append(res.SplitPaths, childLabel)
	}

	return dirPlan
}

func hasSplittableChildMap(m *yaml.Node) bool {
	seen := make(map[string]bool)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if checkEntrySplittable(m.Content[i], m.Content[i+1], false, seen) == "" {
			return true
		}
	}
	return false
}

func matchSplitIntent(parentParts []string, key string, patterns [][]splitSegment) (endsHere, continues bool) {
	depth := len(parentParts)
	if len(patterns) == 0 {
		// Default mode: split top-level maps one level.
		if depth == 0 {
			return true, false
		}
		if depth == 1 {
			return true, false
		}
		return false, false
	}

	for _, pat := range patterns {
		if len(pat) <= depth {
			continue
		}
		prefixMatch := true
		for i := 0; i < depth; i++ {
			if !pat[i].wildcard && pat[i].key != parentParts[i] {
				prefixMatch = false
				break
			}
		}
		if !prefixMatch {
			continue
		}
		seg := pat[depth]
		if !seg.wildcard && seg.key != key {
			continue
		}
		if len(pat) == depth+1 {
			endsHere = true
		} else {
			continues = true
		}
	}
	return endsHere, continues
}

func keepReasonForUntargeted(vNode *yaml.Node) string {
	if vNode.Kind != yaml.MappingNode {
		return "not a map"
	}
	return "not selected by --split"
}

func checkEntrySplittable(kNode, vNode *yaml.Node, mustBeDir bool, seenLower map[string]bool) string {
	if kNode.Kind != yaml.ScalarNode || (kNode.Tag != "" && kNode.Tag != "!!str") {
		return "non-string key"
	}
	if kNode.Anchor != "" {
		return "anchored key"
	}
	if vNode.Kind == yaml.AliasNode {
		return "alias value"
	}
	if vNode.Kind != yaml.MappingNode {
		return "not a map"
	}
	if len(vNode.Content) == 0 {
		return "empty map"
	}
	if vNode.Anchor != "" {
		return "anchored value"
	}
	if vNode.Style == yaml.FlowStyle {
		return "flow-style map"
	}
	if hasNodeComments(kNode) || hasNodeComments(vNode) {
		return "key has comments"
	}
	name := kNode.Value
	if !isSafeFilename(name) {
		return "unsafe filename"
	}
	if mustBeDir && filepath.Ext(name) != "" {
		return "key contains extension dot"
	}
	lower := strings.ToLower(name)
	if seenLower[lower] {
		return "duplicate or case-colliding key"
	}
	return ""
}

func hasNodeComments(n *yaml.Node) bool {
	return n.HeadComment != "" || n.LineComment != "" || n.FootComment != ""
}

func isSafeFilename(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	return true
}

func renderDirFiles(dir *unpackDirNode, ext string, styleOpts *filetree.Options, out map[string][]byte, fileList *[]string) error {
	if len(dir.kept) > 0 {
		m := &yaml.Node{
			Kind:    yaml.MappingNode,
			Tag:     "!!map",
			Content: dir.kept,
		}
		if dir.relDir == "" && dir.rootComments != nil {
			m.HeadComment = dir.rootComments.HeadComment
			m.FootComment = dir.rootComments.FootComment
		}
		relPath := joinRelPath(dir.relDir, "@"+ext)
		data, err := marshalToFormat(m, FormatYAML, styleOpts)
		if err != nil {
			return err
		}
		out[relPath] = data
		*fileList = append(*fileList, relPath)
	}

	for _, entry := range dir.entries {
		if entry.fileNode != nil {
			relPath := joinRelPath(dir.relDir, entry.keyNode.Value+ext)
			data, err := marshalToFormat(entry.fileNode, FormatYAML, styleOpts)
			if err != nil {
				return err
			}
			out[relPath] = data
			*fileList = append(*fileList, relPath)
			continue
		}
		if entry.dirNode != nil {
			if err := renderDirFiles(entry.dirNode, ext, styleOpts, out, fileList); err != nil {
				return err
			}
		}
	}
	return nil
}

type dirChildItem struct {
	entryName string
	keys      []string
	dirNode   *unpackDirNode
	valNode   *yaml.Node
	keyNode   *yaml.Node
}

// buildExpectedNode constructs a clone of rootNode whose split levels reflect the
// deterministic filetree traversal order, and populates result.Reordered.
func buildExpectedNode(rootNode *yaml.Node, rootPlan *unpackDirNode, ext string, res *UnpackResult) *yaml.Node {
	expected := deepCopyYAMLNode(rootNode)
	reorderNodeFromPlan(expected, rootPlan, ext, res)
	return expected
}

func reorderNodeFromPlan(mapping *yaml.Node, dirPlan *unpackDirNode, ext string, res *UnpackResult) {
	var items []dirChildItem
	if len(dirPlan.kept) > 0 {
		keptKeys := make([]string, 0, len(dirPlan.kept)/2)
		for i := 0; i+1 < len(dirPlan.kept); i += 2 {
			keptKeys = append(keptKeys, dirPlan.kept[i].Value)
		}
		items = append(items, dirChildItem{
			entryName: "@" + ext,
			keys:      keptKeys,
		})
	}
	for _, entry := range dirPlan.entries {
		if entry.fileNode != nil {
			items = append(items, dirChildItem{
				entryName: entry.keyNode.Value + ext,
				keys:      []string{entry.keyNode.Value},
			})
		} else if entry.dirNode != nil {
			items = append(items, dirChildItem{
				entryName: entry.keyNode.Value,
				keys:      []string{entry.keyNode.Value},
				dirNode:   entry.dirNode,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].entryName < items[j].entryName
	})

	packedOrder := make([]string, 0, len(dirPlan.origKeys))
	for _, item := range items {
		packedOrder = append(packedOrder, item.keys...)
	}

	if !slicesEqual(dirPlan.origKeys, packedOrder) {
		res.Reordered = append(res.Reordered, dirPlan.pathLabel)
		reorderMappingKeys(mapping, packedOrder)
	}

	// Recurse into child directory plans to check/apply nested reorderings.
	valByKey := make(map[string]*yaml.Node, len(mapping.Content)/2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		valByKey[mapping.Content[i].Value] = mapping.Content[i+1]
	}
	for _, entry := range dirPlan.entries {
		if entry.dirNode != nil {
			if childMap, ok := valByKey[entry.keyNode.Value]; ok {
				reorderNodeFromPlan(childMap, entry.dirNode, ext, res)
			}
		}
	}
}

func reorderMappingKeys(mapping *yaml.Node, order []string) {
	if len(order) != len(mapping.Content)/2 {
		return
	}
	pairs := make(map[string][2]*yaml.Node, len(order))
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		pairs[mapping.Content[i].Value] = [2]*yaml.Node{mapping.Content[i], mapping.Content[i+1]}
	}
	reordered := make([]*yaml.Node, 0, len(mapping.Content))
	for _, k := range order {
		p, ok := pairs[k]
		if !ok {
			return
		}
		reordered = append(reordered, p[0], p[1])
	}
	mapping.Content = reordered
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func detectCrossFileAnchors(files map[string][]byte, log logger.Logger) bool {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, p := range paths {
		data := files[p]
		if len(data) == 0 {
			continue
		}
		defined := make(map[string]bool)
		var aliases []string
		err := yamldirective.Accept(data, p, log, func(cleaned []byte) error {
			defined = make(map[string]bool)
			aliases = aliases[:0]
			loader, err := yaml.NewLoader(bytes.NewReader(cleaned))
			if err != nil {
				return err
			}
			var doc yaml.Node
			if err := loader.Load(&doc); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			collectAnchorsAndAliases(&doc, defined, &aliases)
			return nil
		})
		if err != nil {
			// An unresolved alias during single-file parse indicates a cross-file anchor.
			return true
		}
		for _, a := range aliases {
			if !defined[a] {
				return true
			}
		}
	}
	return false
}

func collectAnchorsAndAliases(n *yaml.Node, defined map[string]bool, aliases *[]string) {
	if n == nil {
		return
	}
	if n.Anchor != "" {
		defined[n.Anchor] = true
	}
	if n.Kind == yaml.AliasNode && n.Value != "" {
		*aliases = append(*aliases, n.Value)
	}
	for _, child := range n.Content {
		collectAnchorsAndAliases(child, defined, aliases)
	}
}

func runUnpackSelfCheck(
	ctx context.Context,
	origNode *yaml.Node,
	expectedNode *yaml.Node,
	plannedFiles map[string][]byte,
	res *UnpackResult,
	opts UnpackOptions,
	styleOpts *filetree.Options,
) error {
	tmpDir, err := os.MkdirTemp("", "fyaml-unpack-check-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory for self-check: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := writeUnpackFiles(tmpDir, plannedFiles); err != nil {
		return fmt.Errorf("failed to stage files for self-check: %w", err)
	}

	packed, err := Pack(ctx, PackOptions{
		Dir:              tmpDir,
		Format:           FormatYAML,
		Mode:             ModePreserve,
		EnableAnchors:    res.NeedsEnableAnchors,
		Indent:           opts.Indent,
		CompactSeqIndent: opts.CompactSeqIndent,
		QuotePreference:  opts.QuotePreference,
		Logger:           opts.Logger,
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSelfCheckFailed, err)
	}

	var expectedBytes []byte
	if expectedNode != nil {
		expectedBytes, err = marshalToFormat(expectedNode, FormatYAML, styleOpts)
		if err != nil {
			return fmt.Errorf("%w: failed to render expected YAML: %w", ErrSelfCheckFailed, err)
		}
	}
	if err := Check(packed, expectedBytes, CheckOptions{Format: FormatYAML}); err != nil {
		return fmt.Errorf("%w: %w", ErrSelfCheckFailed, err)
	}

	// If keys were reordered, also verify canonical output matches input identically.
	if len(res.Reordered) > 0 && origNode != nil {
		packedCanon, err := Pack(ctx, PackOptions{
			Dir:              tmpDir,
			Format:           FormatYAML,
			Mode:             ModeCanonical,
			EnableAnchors:    res.NeedsEnableAnchors,
			Indent:           opts.Indent,
			CompactSeqIndent: opts.CompactSeqIndent,
			QuotePreference:  opts.QuotePreference,
			Logger:           opts.Logger,
		})
		if err != nil {
			return fmt.Errorf("%w: canonical check failed: %w", ErrSelfCheckFailed, err)
		}
		decoded, err := filetree.DecodePreservingBinary(origNode)
		if err != nil {
			return fmt.Errorf("%w: canonical decode failed: %w", ErrSelfCheckFailed, err)
		}
		expectedCanon, err := marshalToFormat(decoded, FormatYAML, styleOpts)
		if err != nil {
			return fmt.Errorf("%w: canonical render failed: %w", ErrSelfCheckFailed, err)
		}
		if err := Check(packedCanon, expectedCanon, CheckOptions{Format: FormatYAML}); err != nil {
			return fmt.Errorf("%w: canonical output mismatch: %w", ErrSelfCheckFailed, err)
		}
	}

	return nil
}

func writeUnpackFiles(baseDir string, files map[string][]byte) error {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, rel := range paths {
		target := filepath.Join(baseDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("failed to create directory for %s: %w", rel, err)
		}
		if err := writeFileAtomic(target, files[rel]); err != nil {
			return fmt.Errorf("failed to write %s: %w", rel, err)
		}
	}
	return nil
}

func writeFileAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	base := filepath.Base(target)
	tmp, err := os.CreateTemp(dir, base+".tmp.*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	ok = true
	return nil
}

func formatUnpackSummary(res *UnpackResult, opts UnpackOptions) string {
	var b strings.Builder
	if opts.DryRun {
		fmt.Fprintf(&b, "Dry run (no files written to %s):\n", opts.Dir)
	} else {
		fmt.Fprintf(&b, "Unpacked %d file(s) to %s:\n", len(res.Files), opts.Dir)
	}

	if len(res.SplitPaths) == 0 {
		b.WriteString("  Split: (none)\n")
	} else {
		fmt.Fprintf(&b, "  Split: %s\n", strings.Join(res.SplitPaths, ", "))
	}

	if len(res.Kept) > 0 {
		b.WriteString("  Kept in parent @:\n")
		for _, k := range res.Kept {
			fmt.Fprintf(&b, "    - %s: %s\n", k.Path, k.Reason)
		}
	}

	for _, r := range res.Reordered {
		fmt.Fprintf(&b, "  Reordered: %s: keys will be packed alphabetically\n", r)
	}

	packCmd := fmt.Sprintf("fyaml %s -m preserve", opts.Dir)
	if res.NeedsEnableAnchors {
		packCmd += " --enable-anchors"
	}
	fmt.Fprintf(&b, "  Pack back: %s\n", packCmd)
	b.WriteString("  Self-check: passed")
	return b.String()
}

func joinDottedPath(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if strings.Contains(p, ".") {
			fmt.Fprintf(&b, "[%q]", p)
			continue
		}
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(p)
	}
	return b.String()
}

func joinRelPath(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func deepCopyYAMLNode(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	cp := *node
	if node.Content != nil {
		cp.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			cp.Content[i] = deepCopyYAMLNode(child)
		}
	}
	return &cp
}
