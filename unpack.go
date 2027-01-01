package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
)

// unpackAfterTempWrite is a test hook. When set, it runs after the planned
// tree is written to a temporary directory and before the pack-back self-check.
var unpackAfterTempWrite func(tempDir string)

// UnpackOptions configures how a YAML file is split into a folder tree.
type UnpackOptions struct {
	// File is the YAML file to unpack (required).
	File string

	// Dir is the destination directory (required).
	Dir string

	// Split lists dotted paths to split. Empty means each top-level map is
	// split one level. Each path segment is an exact key or *, which matches
	// exactly one level. Quote a key that contains dots: config["app.yaml"].
	Split []string

	// DryRun plans the tree and runs the self-check without writing Dir.
	DryRun bool

	// Force allows writing into a destination that already exists and is not empty.
	Force bool

	// Logger is an optional logger for warnings and verbose output. If nil, no
	// logging is performed.
	Logger Logger
}

// UnpackResult is the outcome of Unpack.
type UnpackResult struct {
	// Files are the relative paths Unpack wrote, or would write on a dry run.
	Files []string

	// Tree is the planned directory tree, as printed by --dry-run.
	Tree string

	// Summary reports what was split, what stayed and why, reorders, and the
	// flags needed to pack the tree back.
	Summary string

	// PackFlags are the flags a plain pack needs to reproduce the preserve-mode
	// rendering of the input. Always includes -m preserve.
	PackFlags []string
}

type stayNote struct {
	path   string
	reason string
}

type splitNote struct {
	path  string
	files []string
}

type unpackPlan struct {
	files      map[string][]byte
	stayed     []stayNote
	split      []splitNote
	reorders   []string
	packFlags  []string
	hasInclude bool
}

// Unpack splits a YAML file into a folder tree that pack can render back.
//
// Unpack is best effort and always verified. It splits map values, leaves
// scalars, lists, anchored maps, unsafe names and commented keys in the parent
// @ file, then packs the planned tree in preserve mode and compares it with
// fyaml's preserve-mode rendering of the input. If they differ, Unpack writes
// nothing and returns ErrUnpackSelfCheck.
//
// UnpackOptions.File and UnpackOptions.Dir are required. An empty Split splits
// each top-level map one level. DryRun skips writing. Force allows a non-empty
// destination.
func Unpack(ctx context.Context, opts UnpackOptions) (*UnpackResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if opts.File == "" {
		return nil, fmt.Errorf("%w", ErrUnpackFileRequired)
	}
	if opts.Dir == "" {
		return nil, fmt.Errorf("%w", ErrUnpackDirRequired)
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	ext, err := unpackExt(opts.File)
	if err != nil {
		return nil, err
	}

	// #nosec G304 -- user-controlled input path is expected for unpack
	data, err := os.ReadFile(opts.File)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", opts.File, err)
	}

	root, err := loadUnpackDocument(data, opts.File)
	if err != nil {
		return nil, err
	}
	if err := checkUnpackTopLevel(root, opts.File); err != nil {
		return nil, err
	}

	specs, err := parseSplitList(opts.Split)
	if err != nil {
		return nil, err
	}

	plan, err := planUnpack(root, ext, specs)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}

	if !opts.DryRun {
		if err := checkDest(opts.Dir, opts.Force); err != nil {
			return nil, err
		}
	}

	if err := selfCheckUnpack(ctx, ext, data, plan, log); err != nil {
		return nil, err
	}

	result := &UnpackResult{
		Files:     sortedKeys(plan.files),
		Tree:      formatUnpackTree(opts.Dir, plan.files),
		PackFlags: plan.packFlags,
	}
	result.Summary = formatUnpackSummary(plan, opts.Dir)

	if opts.DryRun {
		return result, nil
	}

	if err := writeUnpackTree(opts.Dir, plan.files, opts.Force); err != nil {
		return nil, err
	}
	return result, nil
}

func unpackExt(file string) (string, error) {
	ext := filepath.Ext(file)
	switch strings.ToLower(ext) {
	case ".yml", ".yaml":
		return ext, nil
	case ".json":
		return "", fmt.Errorf("%w: %s (unpack reads a .yml or .yaml file)", ErrUnpackJSON, file)
	default:
		if ext == "" {
			return "", fmt.Errorf("unpack input must be a .yml or .yaml file: %s", file)
		}
		return "", fmt.Errorf("unpack input must be a .yml or .yaml file: %s", file)
	}
}

func parseSplitList(paths []string) ([][]splitSeg, error) {
	if len(paths) == 0 {
		return [][]splitSeg{{{wild: true}}}, nil
	}
	specs := make([][]splitSeg, 0, len(paths))
	for _, p := range paths {
		segs, err := parseSplitPath(p)
		if err != nil {
			return nil, err
		}
		specs = append(specs, segs)
	}
	return specs, nil
}

func loadUnpackDocument(data []byte, filename string) (*yaml.Node, error) {
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", filename, err)
	}
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		if err := loader.Load(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to parse %s: %w", filename, err)
		}
		if len(doc.Content) == 0 {
			continue
		}
		docs = append(docs, doc.Content[0])
	}
	if len(docs) == 0 {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	}
	if len(docs) > 1 {
		return nil, fmt.Errorf("%w: %s", ErrUnpackMultiDoc, filename)
	}
	return docs[0], nil
}

func checkUnpackTopLevel(root *yaml.Node, filename string) error {
	if root.Kind == yaml.MappingNode {
		return nil
	}
	kind := "a scalar"
	if root.Kind == yaml.SequenceNode {
		kind = "a list"
	}
	return fmt.Errorf("cannot unpack %s: the top level is %s, and fyaml folders need a map at the top", filename, kind)
}

func checkDest(dir string, force bool) error {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat destination %s: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read destination %s: %w", dir, err)
	}
	if len(entries) > 0 && !force {
		return fmt.Errorf("%w: %s (use --force to write into it)", ErrUnpackDestNotEmpty, dir)
	}
	return nil
}

func planUnpack(root *yaml.Node, ext string, specs [][]splitSeg) (*unpackPlan, error) {
	plan := &unpackPlan{files: map[string][]byte{}}
	plan.hasInclude = nodeHasInclude(root)

	matched := make([]bool, len(specs))
	stayed := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	copyMapMeta(stayed, root)

	extracted := 0
	collisions := caseCollisions(root)
	lowerNames := map[string]string{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		val := root.Content[i+1]
		path := []string{key.Value}
		display := keyDisplay(key)

		open, splitOne, matchIdx := shouldOpen(path, specs)
		for _, idx := range matchIdx {
			matched[idx] = true
		}

		if !open {
			appendMap(stayed, key, val)
			plan.stayed = append(plan.stayed, stayNote{path: display, reason: "not selected by --split"})
			continue
		}

		reason := extractBlockReason(key, val, lowerNames)
		if reason == "" && collisions[strings.ToLower(key.Value)] {
			reason = "case-insensitive collision with a sibling"
		}
		if reason != "" {
			appendMap(stayed, key, val)
			plan.stayed = append(plan.stayed, stayNote{path: display, reason: reason})
			continue
		}
		if reason := folderMapStayReason(val); reason != "" {
			appendMap(stayed, key, val)
			plan.stayed = append(plan.stayed, stayNote{path: display, reason: reason})
			continue
		}

		// Root files merge and do not become keys, so a top-level map is
		// always written as a folder.
		childFiles, childSplit, childStay, childReorder, wrote, err := planSplitMap(val, path, display, ext, specs, matched, splitOne)
		if err != nil {
			return nil, err
		}
		if !wrote {
			appendMap(stayed, key, val)
			plan.stayed = append(plan.stayed, stayNote{path: display, reason: "no map children to split"})
			continue
		}
		for rel, body := range childFiles {
			plan.files[filepath.ToSlash(filepath.Join(key.Value, rel))] = body
		}
		plan.split = append(plan.split, childSplit...)
		plan.stayed = append(plan.stayed, childStay...)
		plan.reorders = append(plan.reorders, childReorder...)
		if packedOrderDiffers(val) {
			plan.reorders = append(plan.reorders, display+": keys will be packed in file name order")
		}
		lowerNames[strings.ToLower(key.Value)] = key.Value
		extracted++
	}

	for i, ok := range matched {
		if !ok {
			return nil, fmt.Errorf("%w: %s did not match any key", ErrInvalidSplitPath, formatSplitPath(specs[i]))
		}
	}

	if extracted == 0 {
		body, err := dumpPreserve(root)
		if err != nil {
			return nil, err
		}
		plan.files["@"+ext] = body
	} else {
		if len(stayed.Content) > 0 || stayed.HeadComment != "" {
			body, err := dumpPreserve(stayed)
			if err != nil {
				return nil, err
			}
			plan.files["@"+ext] = body
		}
		if reorder := rootReorder(root, plan.files, ext); reorder {
			plan.reorders = append(plan.reorders, "top-level keys will be packed in file name order")
		}
	}

	plan.packFlags = []string{"-m", "preserve"}
	if plan.hasInclude {
		plan.packFlags = append(plan.packFlags, "--includes=false")
	}
	detectFileNameOrderReorders(plan, root, ext)
	return plan, nil
}

func planSplitMap(m *yaml.Node, path []string, display, ext string, specs [][]splitSeg, matched []bool, splitOne bool) (map[string][]byte, []splitNote, []stayNote, []string, bool, error) {
	files := map[string][]byte{}
	var splits []splitNote
	var stayedNotes []stayNote
	var reorders []string

	stayed := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	copyMapMeta(stayed, m)

	extracted := 0
	collisions := caseCollisions(m)
	lowerNames := map[string]string{}
	var extractedFiles []string

	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		val := m.Content[i+1]
		childPath := append(append([]string{}, path...), key.Value)
		childDisplay := display + "." + keyDisplay(key)

		open, childSplitOne, matchIdx := shouldOpen(childPath, specs)
		for _, idx := range matchIdx {
			matched[idx] = true
		}
		if splitOne {
			open = true
		}
		if wildcardPrefix(childPath, specs) {
			open = true
			childSplitOne = true
		}

		if !open {
			appendMap(stayed, key, val)
			continue
		}

		reason := extractBlockReason(key, val, lowerNames)
		if reason == "" && collisions[strings.ToLower(key.Value)] {
			reason = "case-insensitive collision with a sibling"
		}
		if reason != "" {
			appendMap(stayed, key, val)
			stayedNotes = append(stayedNotes, stayNote{path: childDisplay, reason: reason})
			continue
		}

		if childSplitOne || hasDeeperSplit(childPath, specs) {
			if reason := folderMapStayReason(val); reason != "" {
				appendMap(stayed, key, val)
				stayedNotes = append(stayedNotes, stayNote{path: childDisplay, reason: reason})
				continue
			}
			deeperOne := childSplitOne || wildcardPrefix(childPath, specs)
			childFiles, childSplit, childStay, childReorder, wrote, err := planSplitMap(val, childPath, childDisplay, ext, specs, matched, deeperOne)
			if err != nil {
				return nil, nil, nil, nil, false, err
			}
			if !wrote {
				if splitOne {
					if reason := fileMapStayReason(val); reason != "" {
						appendMap(stayed, key, val)
						stayedNotes = append(stayedNotes, stayNote{path: childDisplay, reason: reason})
						continue
					}
					body, dumpErr := dumpPreserve(val)
					if dumpErr != nil {
						return nil, nil, nil, nil, false, dumpErr
					}
					name := key.Value + ext
					files[name] = body
					lowerNames[strings.ToLower(key.Value)] = key.Value
					extractedFiles = append(extractedFiles, name)
					extracted++
					continue
				}
				appendMap(stayed, key, val)
				stayedNotes = append(stayedNotes, stayNote{path: childDisplay, reason: "no map children to split"})
				continue
			}
			for rel, body := range childFiles {
				files[filepath.ToSlash(filepath.Join(key.Value, rel))] = body
			}
			splits = append(splits, childSplit...)
			stayedNotes = append(stayedNotes, childStay...)
			reorders = append(reorders, childReorder...)
			if packedOrderDiffers(val) {
				reorders = append(reorders, childDisplay+": keys will be packed in file name order")
			}
			lowerNames[strings.ToLower(key.Value)] = key.Value
			extractedFiles = append(extractedFiles, key.Value+"/")
			extracted++
			continue
		}

		if reason := fileMapStayReason(val); reason != "" {
			appendMap(stayed, key, val)
			stayedNotes = append(stayedNotes, stayNote{path: childDisplay, reason: reason})
			continue
		}
		body, err := dumpPreserve(val)
		if err != nil {
			return nil, nil, nil, nil, false, err
		}
		name := key.Value + ext
		files[name] = body
		lowerNames[strings.ToLower(key.Value)] = key.Value
		extractedFiles = append(extractedFiles, name)
		extracted++
	}

	if extracted == 0 {
		return nil, nil, stayedNotes, nil, false, nil
	}

	if len(stayed.Content) > 0 {
		body, err := dumpPreserve(stayed)
		if err != nil {
			return nil, nil, nil, nil, false, err
		}
		files["@"+ext] = body
	}

	sort.Strings(extractedFiles)
	splits = append([]splitNote{{path: display, files: extractedFiles}}, splits...)
	return files, splits, stayedNotes, reorders, true, nil
}

func shouldOpen(path []string, specs [][]splitSeg) (open, splitOne bool, matched []int) {
	for i, spec := range specs {
		if splitPathMatches(path, spec) {
			open = true
			splitOne = true
			matched = append(matched, i)
			continue
		}
		if splitPathHasPrefix(path, spec) {
			open = true
			matched = append(matched, i)
			if spec[len(path)].wild {
				splitOne = true
			}
		}
	}
	return open, splitOne, matched
}

func wildcardPrefix(path []string, specs [][]splitSeg) bool {
	for _, spec := range specs {
		if splitPathHasPrefix(path, spec) && spec[len(path)].wild {
			return true
		}
	}
	return false
}

func hasDeeperSplit(path []string, specs [][]splitSeg) bool {
	for _, spec := range specs {
		if splitPathHasPrefix(path, spec) {
			return true
		}
	}
	return false
}

func extractBlockReason(key, val *yaml.Node, lowerNames map[string]string) string {
	if key.Kind != yaml.ScalarNode || !isStringKey(key) {
		return "non-string key"
	}
	if reason := unsafeNameReason(key.Value); reason != "" {
		return reason
	}
	if nodeHasComment(key) || nodeHasComment(val) {
		return "has a comment that a folder can't hold"
	}
	if reason := derivedKeyReason(key); reason != "" {
		return reason
	}
	if val.Kind == yaml.AliasNode {
		return "alias"
	}
	if val.Kind != yaml.MappingNode {
		if val.Kind == yaml.SequenceNode {
			return "list"
		}
		return "scalar"
	}
	if val.Anchor != "" {
		return "anchor on value"
	}
	if lowerNames != nil {
		if prev, ok := lowerNames[strings.ToLower(key.Value)]; ok && prev != key.Value {
			return fmt.Sprintf("case-insensitive collision with %s", prev)
		}
		if prev, ok := lowerNames[strings.ToLower(key.Value)]; ok && prev == key.Value {
			return "duplicate key"
		}
	}
	return ""
}

func fileMapStayReason(val *yaml.Node) string {
	if val == nil || val.Kind != yaml.MappingNode {
		return ""
	}
	if len(val.Content) == 0 {
		return "empty map"
	}
	if val.Style&yaml.FlowStyle != 0 {
		return "flow style can't be kept in a file"
	}
	if mapHasExplicitTag(val) && (val.Tag == "!!map" || val.Tag == "") {
		return "a !!map tag can't be kept in a file"
	}
	return ""
}

func folderMapStayReason(val *yaml.Node) string {
	if val == nil || val.Kind != yaml.MappingNode {
		return ""
	}
	if val.Style&yaml.FlowStyle != 0 {
		return "flow style can't be kept in a folder"
	}
	if mapHasExplicitTag(val) {
		return "its tag can't be kept in a folder"
	}
	return ""
}

func mapHasExplicitTag(n *yaml.Node) bool {
	return n != nil && n.Style&yaml.TaggedStyle != 0
}

var yaml11Base60Key = regexp.MustCompile(`^[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+(?:\.[0-9_]*)?$`)

func yaml11BoolKey(s string) bool {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON",
		"n", "N", "no", "No", "NO", "off", "Off", "OFF":
		return true
	}
	return false
}

func caseCollisions(m *yaml.Node) map[string]bool {
	groups := map[string][]string{}
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		val := m.Content[i+1]
		if extractBlockReason(key, val, nil) != "" {
			continue
		}
		lower := strings.ToLower(key.Value)
		groups[lower] = append(groups[lower], key.Value)
	}
	out := map[string]bool{}
	for lower, names := range groups {
		seen := map[string]bool{}
		for _, n := range names {
			seen[n] = true
		}
		if len(seen) > 1 {
			out[lower] = true
		}
	}
	return out
}

func derivedKeyReason(key *yaml.Node) string {
	if !derivedKeyChanges(key) {
		return ""
	}
	if key.Tag == "!!str" {
		return "its tag can't be kept in a file name"
	}
	switch key.Style {
	case yaml.DoubleQuotedStyle, yaml.SingleQuotedStyle, yaml.LiteralStyle, yaml.FoldedStyle, yaml.TaggedStyle:
		return "its quoting can't be kept in a file name"
	}
	return "a file name would quote this key"
}

func derivedKeyChanges(key *yaml.Node) bool {
	authored, err := dumpKey(key)
	if err != nil {
		return true
	}
	packed, err := dumpKey(derivedKeyNode(key))
	if err != nil {
		return true
	}
	return authored != packed
}

func derivedKeyNode(key *yaml.Node) *yaml.Node {
	derived := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key.Value}
	if yaml11BoolKey(key.Value) || yaml11Base60Key.MatchString(key.Value) || strings.Contains(key.Value, "\n") {
		derived.Style = yaml.SingleQuotedStyle
		if strings.Contains(key.Value, "\n") {
			derived.Style = yaml.DoubleQuotedStyle
		}
	}
	return derived
}

func dumpKey(key *yaml.Node) (string, error) {
	m := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			key,
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
		},
	}
	b, err := dumpPreserve(m)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	return line, nil
}

func isStringKey(key *yaml.Node) bool {
	if key.Kind != yaml.ScalarNode {
		return false
	}
	switch key.Tag {
	case "", "!!str":
		return true
	default:
		return false
	}
}

func unsafeNameReason(name string) string {
	if name == "" {
		return "empty key"
	}
	if name == "." || name == ".." {
		return "unsafe file name"
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return "unsafe file name"
	}
	if strings.HasPrefix(name, "@") || strings.HasPrefix(name, ".") {
		return "unsafe file name"
	}
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			return "unsafe file name"
		}
	}
	return ""
}

func keyDisplay(key *yaml.Node) string {
	if key.Kind != yaml.ScalarNode {
		return fmt.Sprintf("%v", key.Kind)
	}
	if strings.Contains(key.Value, ".") {
		return fmt.Sprintf("%q", key.Value)
	}
	return key.Value
}

func appendMap(m, key, val *yaml.Node) {
	m.Content = append(m.Content, key, val)
}

func copyMapMeta(dst, src *yaml.Node) {
	dst.HeadComment = src.HeadComment
	dst.LineComment = src.LineComment
	dst.FootComment = src.FootComment
	dst.Style = src.Style
	dst.Tag = src.Tag
	if dst.Tag == "" {
		dst.Tag = "!!map"
	}
}

func packedOrderDiffers(m *yaml.Node) bool {
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	var keys []string
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Kind == yaml.ScalarNode {
			keys = append(keys, k.Value)
		}
	}
	sorted := append([]string{}, keys...)
	sort.Strings(sorted)
	for i := range keys {
		if keys[i] != sorted[i] {
			return true
		}
	}
	return false
}

func rootReorder(root *yaml.Node, files map[string][]byte, ext string) bool {
	order := packedRootOrder(root, files, ext)
	var orig []string
	for i := 0; i+1 < len(root.Content); i += 2 {
		orig = append(orig, root.Content[i].Value)
	}
	if len(order) != len(orig) {
		return true
	}
	for i := range orig {
		if orig[i] != order[i] {
			return true
		}
	}
	return false
}

func packedRootOrder(root *yaml.Node, files map[string][]byte, ext string) []string {
	inParent := map[string]bool{}
	if body, ok := files["@"+ext]; ok {
		n, err := loadUnpackDocument(body, "@"+ext)
		if err == nil && n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				inParent[n.Content[i].Value] = true
			}
		}
	}
	var parentKeys, extracted []string
	for i := 0; i+1 < len(root.Content); i += 2 {
		k := root.Content[i].Value
		if inParent[k] {
			parentKeys = append(parentKeys, k)
		} else {
			extracted = append(extracted, k)
		}
	}
	sort.Strings(extracted)
	return append(parentKeys, extracted...)
}

func detectFileNameOrderReorders(plan *unpackPlan, root *yaml.Node, ext string) {
	// mappingReorder reports original key order vs sorted keys. Pack uses file
	// name order, which is the same as sorted keys for the names unpack writes.
	_ = ext
	seen := map[string]bool{}
	var out []string
	for _, r := range plan.reorders {
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	plan.reorders = out
	_ = root
}

func dumpPreserve(n *yaml.Node) ([]byte, error) {
	opts := &filetree.Options{
		Mode:   filetree.ModePreserve,
		Indent: 2,
	}
	return filetree.EncodeYAML(n, opts)
}

func nodeHasComment(n *yaml.Node) bool {
	return n != nil && (n.HeadComment != "" || n.LineComment != "" || n.FootComment != "")
}

func nodeHasInclude(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if n.Tag == "!include" || n.Tag == "!include-text" {
		return true
	}
	if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, "<<include(") {
		return true
	}
	for _, c := range n.Content {
		if nodeHasInclude(c) {
			return true
		}
	}
	if n.Alias != nil && nodeHasInclude(n.Alias) {
		return true
	}
	return false
}

func selfCheckUnpack(ctx context.Context, ext string, data []byte, plan *unpackPlan, log Logger) error {
	tmp, err := os.MkdirTemp("", "fyaml-unpack-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if err := writeFiles(tmp, plan.files); err != nil {
		return err
	}
	if unpackAfterTempWrite != nil {
		unpackAfterTempWrite(tmp)
	}

	includes := IncludesOn
	if plan.hasInclude {
		includes = IncludesOff
	}

	expectedDir, err := os.MkdirTemp("", "fyaml-unpack-expected-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(expectedDir) }()
	// #nosec G703 -- expectedDir is a fresh temp directory created above
	if err := os.WriteFile(filepath.Join(expectedDir, "@"+ext), data, 0o600); err != nil {
		return err
	}

	packOpts := PackOptions{
		Dir:      tmp,
		Mode:     ModePreserve,
		Includes: includes,
		Logger:   log,
	}
	got, err := Pack(ctx, packOpts)
	if err != nil {
		return fmt.Errorf("%w: packing the planned tree: %v", ErrUnpackSelfCheck, err)
	}

	expectedOpts := packOpts
	expectedOpts.Dir = expectedDir
	want, err := Pack(ctx, expectedOpts)
	if err != nil {
		return fmt.Errorf("%w: preserve-mode rendering of the input: %v", ErrUnpackSelfCheck, err)
	}

	if bytes.Equal(got, want) {
		return nil
	}
	if preserveEqualIgnoreMapOrder(got, want) {
		return nil
	}
	return selfCheckDiff(got, want)
}

func selfCheckDiff(got, want []byte) error {
	gotLines := strings.Split(string(got), "\n")
	wantLines := strings.Split(string(want), "\n")
	n := len(gotLines)
	if len(wantLines) > n {
		n = len(wantLines)
	}
	for i := 0; i < n; i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			return fmt.Errorf("%w: first differing line %d:\n  packed: %s\n  expected: %s", ErrUnpackSelfCheck, i+1, g, w)
		}
	}
	return fmt.Errorf("%w", ErrUnpackSelfCheck)
}

func preserveEqualIgnoreMapOrder(got, want []byte) bool {
	g, err := loadUnpackDocument(got, "packed")
	if err != nil {
		return false
	}
	w, err := loadUnpackDocument(want, "expected")
	if err != nil {
		return false
	}
	return nodesEqualIgnoreMapOrder(g, w)
}

func nodesEqualIgnoreMapOrder(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || a.Anchor != b.Anchor || a.Style != b.Style {
		return false
	}
	if a.HeadComment != b.HeadComment || a.LineComment != b.LineComment || a.FootComment != b.FootComment {
		return false
	}
	if a.Kind == yaml.AliasNode {
		av, bv := "", ""
		if a.Alias != nil {
			av = a.Alias.Anchor
		}
		if b.Alias != nil {
			bv = b.Alias.Anchor
		}
		return av == bv && a.Value == b.Value
	}
	if a.Kind == yaml.MappingNode {
		if len(a.Content) != len(b.Content) {
			return false
		}
		used := make([]bool, len(b.Content)/2)
		for i := 0; i+1 < len(a.Content); i += 2 {
			found := false
			for j := 0; j+1 < len(b.Content); j += 2 {
				if used[j/2] {
					continue
				}
				if nodesEqualIgnoreMapOrder(a.Content[i], b.Content[j]) && nodesEqualIgnoreMapOrder(a.Content[i+1], b.Content[j+1]) {
					used[j/2] = true
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	if len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !nodesEqualIgnoreMapOrder(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}

func writeUnpackTree(dir string, files map[string][]byte, force bool) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create destination %s: %w", dir, err)
	}
	if !force {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("%w: %s (use --force to write into it)", ErrUnpackDestNotEmpty, dir)
		}
	}
	return writeFiles(dir, files)
}

func writeFiles(dir string, files map[string][]byte) error {
	for _, rel := range sortedKeys(files) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return fmt.Errorf("failed to create directory for %s: %w", rel, err)
		}
		// #nosec G306 - 0644 is standard for config files, umask applies
		if err := os.WriteFile(path, files[rel], 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", rel, err)
		}
	}
	return nil
}

func sortedKeys(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func formatUnpackTree(dir string, files map[string][]byte) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s/\n", dir)
	type node struct {
		name     string
		children map[string]*node
		file     bool
	}
	root := &node{children: map[string]*node{}}
	for _, rel := range sortedKeys(files) {
		parts := strings.Split(rel, "/")
		cur := root
		for i, p := range parts {
			if cur.children[p] == nil {
				cur.children[p] = &node{name: p, children: map[string]*node{}}
			}
			cur = cur.children[p]
			if i == len(parts)-1 {
				cur.file = true
			}
		}
	}
	var walk func(n *node, prefix string)
	walk = func(n *node, prefix string) {
		names := make([]string, 0, len(n.children))
		for name := range n.children {
			names = append(names, name)
		}
		sort.Strings(names)
		for i, name := range names {
			child := n.children[name]
			last := i == len(names)-1
			branch := "├── "
			next := prefix + "│   "
			if last {
				branch = "└── "
				next = prefix + "    "
			}
			label := name
			if !child.file {
				label += "/"
			}
			fmt.Fprintf(&b, "%s%s%s\n", prefix, branch, label)
			if !child.file {
				walk(child, next)
			}
		}
	}
	walk(root, "")
	return b.String()
}

func formatUnpackSummary(plan *unpackPlan, dir string) string {
	var b strings.Builder
	for _, s := range plan.split {
		fmt.Fprintf(&b, "split %s into %s\n", s.path, strings.Join(s.files, ", "))
	}
	for _, s := range plan.stayed {
		if stayReasonUsesColon(s.reason) {
			fmt.Fprintf(&b, "kept %s: %s\n", s.path, s.reason)
			continue
		}
		fmt.Fprintf(&b, "kept %s (%s)\n", s.path, s.reason)
	}
	for _, r := range plan.reorders {
		fmt.Fprintf(&b, "%s\n", r)
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", dir, strings.Join(plan.packFlags, " "))
	return b.String()
}

func stayReasonUsesColon(reason string) bool {
	switch reason {
	case "has a comment that a folder can't hold",
		"its quoting can't be kept in a file name",
		"its tag can't be kept in a file name",
		"a file name would quote this key",
		"empty map",
		"flow style can't be kept in a file",
		"flow style can't be kept in a folder",
		"a !!map tag can't be kept in a file",
		"its tag can't be kept in a folder":
		return true
	}
	return false
}
