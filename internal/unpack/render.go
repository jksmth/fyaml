package unpack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/pack"
)

func renderPlan(plan *unpackPlan) (map[string][]byte, error) {
	out := make(map[string][]byte, len(plan.files))
	for _, f := range plan.files {
		body, err := dumpPreserve(f.Node)
		if err != nil {
			return nil, err
		}
		out[f.Rel] = body
	}
	return out, nil
}

func dumpPreserve(n *yaml.Node) ([]byte, error) {
	opts := &pack.Options{
		Mode:   pack.ModePreserve,
		Indent: 2,
	}
	return pack.EncodeYAML(n, opts)
}

// PackRequest is what the self-check asks Pack to pack.
type PackRequest struct {
	Dir         string
	Mode        string
	IncludesOff bool
	YAMLVersion string
}

// packBackOptions are the options that pack the planned tree back.
func packBackOptions(plan *unpackPlan, opts Options) PackRequest {
	return PackRequest{Dir: opts.Dir, Mode: "preserve", IncludesOff: plan.hasInclude, YAMLVersion: opts.YAMLVersion}
}

func buildResult(plan *unpackPlan, rendered map[string][]byte, opts Options) *Result {
	flags := []string{"-m", "preserve"}
	packBack := packBackOptions(plan, opts)
	if packBack.IncludesOff {
		flags = append(flags, "--includes=false")
	}
	if opts.YAMLVersion != "auto" {
		flags = append(flags, "--yaml-version", opts.YAMLVersion)
	}
	result := &Result{
		Files:     sortedKeys(rendered),
		Splits:    plan.splits,
		Kept:      plan.kept,
		Reordered: plan.reordered,
		EmptyRoot: plan.emptyRoot,
		PackBack: PackBack{
			Dir:         opts.Dir,
			IncludesOff: packBack.IncludesOff,
			YAMLVersion: opts.YAMLVersion,
			Flags:       flags,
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

func formatSummary(result *Result) string {
	var b strings.Builder
	for _, s := range result.Splits {
		fmt.Fprintf(&b, "split %s into %s\n", mapLabel(s.Path), strings.Join(splitSummaryNames(s.Files), ", "))
	}
	for _, k := range result.Kept {
		if surprisingStay(k.Reason) {
			fmt.Fprintf(&b, "kept %s: %s\n", k.Path, k.Message)
		}
	}
	if result.EmptyRoot {
		fmt.Fprintf(&b, "empty map: wrote %s\n", emptyRootFile(result))
	}
	for _, path := range result.Reordered {
		fmt.Fprintf(&b, "%s: keys will be packed in file name order\n", mapLabel(path))
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", shellQuote(result.PackBack.Dir), strings.Join(result.PackBack.Flags, " "))
	return b.String()
}

// surprisingStay reports whether Summary prints this stay. Expected stays such
// as a scalar or an unselected key stay in Result.Kept and in debug logs.
func surprisingStay(reason Reason) bool {
	switch reason {
	case ReasonNotSelected, ReasonScalar, ReasonList, ReasonAlias,
		ReasonNoMapChildren, ReasonNotExtracted:
		return false
	default:
		return true
	}
}

// mapLabel names a map in the summary. The top-level map has an empty path.
func mapLabel(path string) string {
	if path == "" {
		return "top level"
	}
	return path
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " \t\n\"'\\$`&;|<>()*?[]#~!{}") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func emptyRootFile(result *Result) string {
	for _, rel := range result.Files {
		if !strings.Contains(rel, "/") && strings.HasPrefix(rel, "@") {
			return rel
		}
	}
	return "@.yml"
}

func formatTree(dir string, files []string) string {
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

func selfCheckUnpack(ctx context.Context, ext string, data []byte, rendered map[string][]byte, plan *unpackPlan, opts Options) error {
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

	expectedDir, err := os.MkdirTemp("", "fyaml-unpack-expected-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(expectedDir) }()
	// #nosec G703 -- expectedDir is a fresh temp directory created above
	if err := os.WriteFile(filepath.Join(expectedDir, "@"+ext), data, 0o600); err != nil {
		return err
	}

	packOpts := packBackOptions(plan, opts)
	packOpts.Dir = tmp
	expectedOpts := packOpts
	expectedOpts.Dir = expectedDir
	if err := comparePacked(ctx, packOpts, expectedOpts, plan); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("context canceled: %w", ctxErr)
		}
		return fmt.Errorf("%w: %w", ErrUnpackSelfCheck, err)
	}
	return nil
}

// comparePacked packs the planned tree and the input in both modes and compares
// the bytes. Preserve mode covers comments, styles, and order. Canonical mode
// covers values: it expands aliases, so it shows an alias that now reads a
// different anchor of the same name.
func comparePacked(ctx context.Context, planned, input PackRequest, plan *unpackPlan) error {
	got, want, err := packBoth(ctx, planned, input)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		if len(plan.reordered) > 0 {
			if want, err = dumpPreserve(plan.packed); err != nil {
				return err
			}
		}
		if !bytes.Equal(got, want) {
			if err := compareMovedComments(got, want); err != nil {
				return err
			}
		}
	}
	planned.Mode, input.Mode = "canonical", "canonical"
	got, want, err = packBoth(ctx, planned, input)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return newPackedDiff(got, want)
	}
	return nil
}

// compareMovedComments accepts a trailing comment that came back at another
// indentation. Pack does that to its own output, because it drops the blank line
// that tied the comment to an outer key. So pack both sides once more, and check
// that no line was lost on the way.
func compareMovedComments(got, want []byte) error {
	gotAgain, err := redump(got)
	if err != nil {
		return err
	}
	wantAgain, err := redump(want)
	if err != nil {
		return err
	}
	if !sameLines(got, want) || !bytes.Equal(gotAgain, wantAgain) {
		return newPackedDiff(got, want)
	}
	return nil
}

// sameLines reports whether a and b hold the same lines, ignoring their order,
// indentation, and blank lines.
func sameLines(a, b []byte) bool {
	return slices.Equal(sortedLines(a), sortedLines(b))
}

func sortedLines(data []byte) []string {
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	slices.Sort(out)
	return out
}

// redump reads rendered YAML and renders it again, as a second pack would.
func redump(data []byte) ([]byte, error) {
	docs, err := pack.DecodeDocuments(data, "unpack.yml", "auto", nil)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("rendered YAML is empty")
	}
	return dumpPreserve(docs[0])
}

func packBoth(ctx context.Context, planned, input PackRequest) (got, want []byte, err error) {
	if got, err = packForSelfCheck(ctx, planned); err != nil {
		return nil, nil, fmt.Errorf("packing the planned tree in %s mode: %w", planned.Mode, err)
	}
	if want, err = packForSelfCheck(ctx, input); err != nil {
		return nil, nil, fmt.Errorf("packing the input in %s mode: %w", input.Mode, err)
	}
	return got, want, nil
}

func packForSelfCheck(ctx context.Context, req PackRequest) ([]byte, error) {
	return pack.Run(ctx, pack.Request{
		Dir:         req.Dir,
		Format:      "yaml",
		Mode:        req.Mode,
		Merge:       "shallow",
		Includes:    !req.IncludesOff,
		YAMLVersion: req.YAMLVersion,
		Anchors:     "global",
		Indent:      2,
		IndentLists: "off",
		Quote:       "single",
		Logger:      nil,
	})
}

// packedDiffError is the first line where the planned tree packs differently.
type packedDiffError struct {
	line      int
	got, want string
}

func (e packedDiffError) Error() string {
	return fmt.Sprintf("first differing line %d:\n  packed: %s\n  expected: %s", e.line, e.got, e.want)
}

func newPackedDiff(got, want []byte) error {
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	i := 0
	for i < len(g) && i < len(w) && g[i] == w[i] {
		i++
	}
	diff := packedDiffError{line: i + 1}
	if i < len(g) {
		diff.got = g[i]
	}
	if i < len(w) {
		diff.want = w[i]
	}
	return diff
}

// writeTree writes the planned files into dir. Dir must be new or empty.
func WriteDest(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create destination %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("failed to open destination %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	return createTree(root, files)
}

// createTree writes files that must not exist yet. A failure removes only the
// files and folders this call created.
func createTree(root *os.Root, files map[string][]byte) error {
	var created, createdDirs []string
	err := func() error {
		for _, rel := range sortedKeys(files) {
			dest := filepath.FromSlash(rel)
			if err := mkdirTracked(root, filepath.Dir(dest), &createdDirs); err != nil {
				return err
			}
			f, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return fmt.Errorf("failed to write %s: %w", rel, err)
			}
			created = append(created, dest)
			_, err = f.Write(files[rel])
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return fmt.Errorf("failed to write %s: %w", rel, err)
			}
		}
		return nil
	}()
	if err != nil {
		for _, dest := range created {
			_ = root.Remove(dest)
		}
		for i := len(createdDirs) - 1; i >= 0; i-- {
			_ = root.Remove(createdDirs[i])
		}
	}
	return err
}

func mkdirTracked(root *os.Root, dir string, created *[]string) error {
	if dir == "." || dir == "" {
		return nil
	}
	if info, err := root.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("cannot write %s: %s is a symlink", filepath.ToSlash(dir), filepath.ToSlash(dir))
		}
		if !info.IsDir() {
			return fmt.Errorf("cannot write %s: %s is not a directory", filepath.ToSlash(dir), filepath.ToSlash(dir))
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if err := mkdirTracked(root, parent, created); err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0o750); err != nil {
		if os.IsExist(err) {
			info, statErr := root.Lstat(dir)
			if statErr != nil {
				return fmt.Errorf("failed to create directory for %s: %w", filepath.ToSlash(dir), err)
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return fmt.Errorf("cannot write %s: %s is not a directory", filepath.ToSlash(dir), filepath.ToSlash(dir))
			}
			return nil
		}
		return fmt.Errorf("failed to create directory for %s: %w", filepath.ToSlash(dir), err)
	}
	*created = append(*created, dir)
	return nil
}

func writeFiles(dir string, files map[string][]byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	for _, rel := range sortedKeys(files) {
		name := filepath.FromSlash(rel)
		if parent := filepath.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o750); err != nil {
				return fmt.Errorf("failed to create directory for %s: %w", rel, err)
			}
		}
		// #nosec G306 - 0644 is standard for config files, umask applies
		if err := root.WriteFile(name, files[rel], 0o644); err != nil {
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
	sort.Slice(keys, func(i, j int) bool {
		return pack.PathLess(keys[i], keys[j])
	})
	return keys
}
