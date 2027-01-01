package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
)

func plannedPath(f plannedFile) string {
	if f.OrderPrefix <= 0 {
		return f.Rel
	}
	dir, base := splitRel(f.Rel)
	if strings.HasPrefix(base, "@") {
		return dir + fmt.Sprintf("@%03d-%s", f.OrderPrefix, strings.TrimPrefix(base, "@"))
	}
	return dir + fmt.Sprintf("%03d-%s", f.OrderPrefix, base)
}

func splitRel(rel string) (string, string) {
	i := strings.LastIndex(rel, "/")
	if i < 0 {
		return "", rel
	}
	return rel[:i+1], rel[i+1:]
}

func renderPlan(plan *unpackPlan) (map[string][]byte, error) {
	out := make(map[string][]byte, len(plan.files))
	for _, f := range plan.files {
		body, err := dumpPreserve(f.Node)
		if err != nil {
			return nil, err
		}
		out[plannedPath(f)] = body
	}
	return out, nil
}

func dumpPreserve(n *yaml.Node) ([]byte, error) {
	opts := &filetree.Options{
		Mode:   filetree.ModePreserve,
		Indent: 2,
	}
	return filetree.EncodeYAML(n, opts)
}

func buildUnpackResult(plan *unpackPlan, rendered map[string][]byte, dir string) *UnpackResult {
	flags := []string{"-m", "preserve"}
	includes := IncludesOn
	if plan.hasInclude {
		flags = append(flags, "--includes=false")
		includes = IncludesOff
	}
	result := &UnpackResult{
		Files:     sortedKeys(rendered),
		Splits:    plan.splits,
		Kept:      plan.kept,
		Reordered: plan.reordered,
		PackBack: UnpackPackBack{
			Options: PackOptions{Dir: dir, Mode: ModePreserve, Includes: includes},
			Flags:   flags,
		},
	}
	return result
}

func splitSummaryNames(files []string) []string {
	out := make([]string, len(files))
	for i, file := range files {
		folder := strings.HasSuffix(file, "/")
		base := strings.TrimSuffix(file, "/")
		if j := strings.LastIndex(base, "/"); j >= 0 {
			base = base[j+1:]
		}
		if folder {
			base += "/"
		}
		out[i] = base
	}
	return out
}

func formatUnpackSummary(result *UnpackResult) string {
	dir := result.PackBack.Options.Dir
	var b strings.Builder
	for _, s := range result.Splits {
		fmt.Fprintf(&b, "split %s into %s\n", s.Path, strings.Join(splitSummaryNames(s.Files), ", "))
	}
	for _, k := range result.Kept {
		fmt.Fprintf(&b, "kept %s: %s\n", k.Path, k.Message)
	}
	for _, path := range result.Reordered {
		if path == "" {
			fmt.Fprintf(&b, "top-level keys will be packed in file name order\n")
			continue
		}
		fmt.Fprintf(&b, "%s: keys will be packed in file name order\n", path)
	}
	for _, path := range result.Overwritten {
		fmt.Fprintf(&b, "overwrote %s\n", path)
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", dir, strings.Join(result.PackBack.Flags, " "))
	return b.String()
}

func formatUnpackTree(dir string, files []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s/\n", dir)
	root := &treeNode{children: map[string]*treeNode{}}
	for _, rel := range files {
		parts := strings.Split(rel, "/")
		cur := root
		for i, p := range parts {
			if cur.children[p] == nil {
				cur.children[p] = &treeNode{name: p, children: map[string]*treeNode{}}
			}
			cur = cur.children[p]
			if i == len(parts)-1 {
				cur.file = true
			}
		}
	}
	writeTree(&b, root, "")
	return b.String()
}

type treeNode struct {
	name     string
	children map[string]*treeNode
	file     bool
}

func writeTree(b *strings.Builder, n *treeNode, prefix string) {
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
		fmt.Fprintf(b, "%s%s%s\n", prefix, branch, label)
		if !child.file {
			writeTree(b, child, next)
		}
	}
}

func selfCheckUnpack(ctx context.Context, ext string, data []byte, rendered map[string][]byte, hasInclude bool, log Logger, afterTempWrite func(string)) error {
	tmp, err := os.MkdirTemp("", "fyaml-unpack-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if err := writeFiles(tmp, rendered); err != nil {
		return err
	}
	if afterTempWrite != nil {
		afterTempWrite(tmp)
	}

	includes := IncludesOn
	if hasInclude {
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

	if bytes.Equal(got, want) || preserveEqualIgnoreMapOrder(got, want) {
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
		return aliasEqual(a, b)
	}
	if a.Kind == yaml.MappingNode {
		return mapsEqualIgnoreOrder(a, b)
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

func aliasEqual(a, b *yaml.Node) bool {
	av, bv := "", ""
	if a.Alias != nil {
		av = a.Alias.Anchor
	}
	if b.Alias != nil {
		bv = b.Alias.Anchor
	}
	return av == bv && a.Value == b.Value
}

func mapsEqualIgnoreOrder(a, b *yaml.Node) bool {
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

func writeUnpackTree(dir string, files map[string][]byte, force bool) ([]string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("failed to create destination %s: %w", dir, err)
	}
	if !force {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		if len(entries) > 0 {
			return nil, unpackFail(ErrDestinationNotEmpty, fmt.Sprintf("%s: %s (use --force to write into it)", ErrDestinationNotEmpty, dir))
		}
	}
	var overwritten []string
	for _, rel := range sortedKeys(files) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err == nil {
			overwritten = append(overwritten, rel)
		}
		if err := writeFileAtomic(path, files[rel]); err != nil {
			return nil, err
		}
	}
	return overwritten, nil
}

func writeFileAtomic(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(dir, ".unpack-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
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
