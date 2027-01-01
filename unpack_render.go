package fyaml

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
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
	opts := &filetree.Options{
		Mode:   filetree.ModePreserve,
		Indent: 2,
	}
	return filetree.EncodeYAML(n, opts)
}

func buildUnpackResult(plan *unpackPlan, rendered map[string][]byte, opts UnpackOptions) *UnpackResult {
	flags := []string{"-m", "preserve"}
	includes := IncludesOn
	if plan.hasInclude {
		flags = append(flags, "--includes=false")
		includes = IncludesOff
	}
	version := opts.YAMLVersion
	if version == "" {
		version = YAMLVersionAuto
	}
	if version != YAMLVersionAuto {
		flags = append(flags, "--yaml-version", string(version))
	}
	result := &UnpackResult{
		Files:       nonNilStrings(sortedKeys(rendered)),
		Splits:      nonNilSplits(plan.splits),
		Kept:        nonNilKept(plan.kept),
		Reordered:   nonNilStrings(plan.reordered),
		Overwritten: []string{},
		LeftInPlace: []string{},
		emptyRoot:   plan.emptyRoot,
		PackBack: UnpackPackBack{
			Options: PackOptions{Dir: opts.Dir, Mode: ModePreserve, Includes: includes, YAMLVersion: version},
			Flags:   nonNilStrings(flags),
		},
	}
	return result
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilSplits(in []UnpackSplit) []UnpackSplit {
	if in == nil {
		return []UnpackSplit{}
	}
	for i := range in {
		in[i].Files = nonNilStrings(in[i].Files)
	}
	return in
}

func nonNilKept(in []UnpackKept) []UnpackKept {
	if in == nil {
		return []UnpackKept{}
	}
	return in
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
	var b strings.Builder
	for _, s := range result.Splits {
		fmt.Fprintf(&b, "split %s into %s\n", mapLabel(s.Path), strings.Join(splitSummaryNames(s.Files), ", "))
	}
	for _, k := range result.Kept {
		fmt.Fprintf(&b, "kept %s: %s\n", k.Path, k.Message)
	}
	if result.emptyRoot {
		fmt.Fprintf(&b, "empty map: wrote %s\n", emptyRootFile(result))
	}
	for _, path := range result.Reordered {
		fmt.Fprintf(&b, "%s: keys will be packed in file name order\n", mapLabel(path))
	}
	for _, path := range result.Overwritten {
		fmt.Fprintf(&b, "overwrote %s\n", path)
	}
	for _, path := range result.LeftInPlace {
		fmt.Fprintf(&b, "left in place %s\n", path)
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", shellQuote(result.PackBack.Options.Dir), strings.Join(result.PackBack.Flags, " "))
	return b.String()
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

func emptyRootFile(result *UnpackResult) string {
	for _, rel := range result.Files {
		if !strings.Contains(rel, "/") && strings.HasPrefix(rel, "@") {
			return rel
		}
	}
	return "@.yml"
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

func selfCheckUnpack(ctx context.Context, ext string, data []byte, rendered map[string][]byte, plan *unpackPlan, opts UnpackOptions) ([]string, error) {
	tmp, err := os.MkdirTemp("", "fyaml-unpack-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	leftovers, err := stageSelfCheckTree(tmp, opts, rendered)
	if err != nil {
		return nil, err
	}
	if unpackAfterTempWrite != nil {
		unpackAfterTempWrite(tmp)
	}

	includes := IncludesOn
	if plan.hasInclude {
		includes = IncludesOff
	}
	version := opts.YAMLVersion
	if version == "" {
		version = YAMLVersionAuto
	}

	expectedDir, err := os.MkdirTemp("", "fyaml-unpack-expected-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(expectedDir) }()
	// #nosec G703 -- expectedDir is a fresh temp directory created above
	if err := os.WriteFile(filepath.Join(expectedDir, "@"+ext), data, 0o600); err != nil {
		return nil, err
	}

	packOpts := PackOptions{
		Dir:         tmp,
		Mode:        ModePreserve,
		Includes:    includes,
		YAMLVersion: version,
		Logger:      logger.Nop(),
	}
	expectedOpts := packOpts
	expectedOpts.Dir = expectedDir
	if err := comparePacked(ctx, packOpts, expectedOpts, plan); err != nil {
		if blockers := loadableLeftovers(leftovers); len(blockers) > 0 && errors.As(err, new(packedDiffError)) {
			return nil, fmt.Errorf("%w: leftover files change the packed result: %s", ErrUnpackSelfCheck, strings.Join(blockers, ", "))
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("context canceled: %w", ctxErr)
		}
		return nil, fmt.Errorf("%w: %w", ErrUnpackSelfCheck, err)
	}
	return leftovers, nil
}

// comparePacked packs the planned tree and the input in both modes and compares
// the bytes. Preserve mode covers comments, styles, and order. Canonical mode
// covers values: it expands aliases, so it shows an alias that now reads a
// different anchor of the same name.
func comparePacked(ctx context.Context, planned, input PackOptions, plan *unpackPlan) error {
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
	planned.Mode, input.Mode = ModeCanonical, ModeCanonical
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
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	return dumpPreserve(doc.Content[0])
}

func packBoth(ctx context.Context, planned, input PackOptions) (got, want []byte, err error) {
	if got, err = Pack(ctx, planned); err != nil {
		return nil, nil, fmt.Errorf("packing the planned tree in %s mode: %w", planned.Mode, err)
	}
	if want, err = Pack(ctx, input); err != nil {
		return nil, nil, fmt.Errorf("packing the input in %s mode: %w", input.Mode, err)
	}
	return got, want, nil
}

func stageSelfCheckTree(tmp string, opts UnpackOptions, rendered map[string][]byte) ([]string, error) {
	var leftovers []string
	if opts.Force {
		if info, err := os.Stat(opts.Dir); err == nil && info.IsDir() {
			if err := copyTree(opts.Dir, tmp); err != nil {
				return nil, err
			}
			leftovers = leftoverFiles(opts.Dir, rendered)
		}
	}
	if err := writeFiles(tmp, rendered); err != nil {
		return nil, err
	}
	return leftovers, nil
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

// writeUnpackTree writes the planned files into dir and returns the existing
// files it replaced, which only happens with force.
func writeUnpackTree(dir string, files map[string][]byte, force bool) ([]string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("failed to create destination %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to open destination %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	if force {
		return forceWriteTree(root, files)
	}
	return []string{}, createTree(root, files)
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

func forceWriteTree(root *os.Root, files map[string][]byte) ([]string, error) {
	type staged struct {
		rel, dest, tmp, aside string
		created               bool
		overwritten           bool
	}
	var items []staged
	var createdDirs []string
	rollback := func() error {
		var restoreErr error
		for i := range items {
			item := &items[i]
			if item.tmp != "" {
				_ = root.Remove(item.tmp)
				item.tmp = ""
			}
			if item.aside != "" {
				if err := root.Rename(item.aside, item.dest); err != nil {
					if restoreErr == nil {
						restoreErr = fmt.Errorf("failed to restore %s from %s: %w", item.rel, filepath.ToSlash(item.aside), err)
					}
					continue
				}
				item.aside = ""
				continue
			}
			if item.created {
				_ = root.Remove(item.dest)
			}
		}
		for i := len(createdDirs) - 1; i >= 0; i-- {
			_ = root.Remove(createdDirs[i])
		}
		return restoreErr
	}
	fail := func(err error) ([]string, error) {
		if restoreErr := rollback(); restoreErr != nil {
			return nil, fmt.Errorf("%w; %v", err, restoreErr)
		}
		return nil, err
	}
	for _, rel := range sortedKeys(files) {
		dest := filepath.FromSlash(rel)
		if err := mkdirTracked(root, filepath.Dir(dest), &createdDirs); err != nil {
			return fail(err)
		}
		tmp, f, err := createRootTemp(root, filepath.Dir(dest), ".unpack-")
		if err != nil {
			return fail(fmt.Errorf("failed to create temp file for %s: %w", rel, err))
		}
		if _, err := f.Write(files[rel]); err != nil {
			_ = f.Close()
			_ = root.Remove(tmp)
			return fail(fmt.Errorf("failed to write %s: %w", rel, err))
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			_ = root.Remove(tmp)
			return fail(fmt.Errorf("failed to write %s: %w", rel, err))
		}
		if err := f.Close(); err != nil {
			_ = root.Remove(tmp)
			return fail(fmt.Errorf("failed to write %s: %w", rel, err))
		}
		info, statErr := root.Lstat(dest)
		if statErr == nil && !info.Mode().IsRegular() {
			_ = root.Remove(tmp)
			return fail(fmt.Errorf("cannot write %s: %s is not a regular file", rel, rel))
		}
		overwritten := statErr == nil && info.Mode().IsRegular()
		aside := ""
		if overwritten {
			aside, err = uniqueRootName(root, filepath.Dir(dest), ".unpack-")
			if err != nil {
				_ = root.Remove(tmp)
				return fail(fmt.Errorf("failed to set aside %s: %w", rel, err))
			}
			if err := root.Rename(dest, aside); err != nil {
				_ = root.Remove(tmp)
				return fail(fmt.Errorf("failed to set aside %s: %w", rel, err))
			}
		}
		items = append(items, staged{
			rel:         rel,
			dest:        dest,
			tmp:         tmp,
			aside:       aside,
			created:     os.IsNotExist(statErr) || aside != "",
			overwritten: overwritten,
		})
	}
	var overwritten []string
	for i := range items {
		if err := root.Rename(items[i].tmp, items[i].dest); err != nil {
			return fail(fmt.Errorf("failed to write %s: %w", items[i].rel, err))
		}
		items[i].tmp = ""
		if items[i].overwritten {
			overwritten = append(overwritten, items[i].rel)
		}
	}
	for i := range items {
		if items[i].aside != "" {
			if err := root.Remove(items[i].aside); err != nil {
				return nil, fmt.Errorf("failed to remove aside file %s: %w", filepath.ToSlash(items[i].aside), err)
			}
			items[i].aside = ""
		}
	}
	if overwritten == nil {
		overwritten = []string{}
	}
	return overwritten, nil
}

func createRootTemp(root *os.Root, dir, prefix string) (string, *os.File, error) {
	for attempt := 0; attempt < 10000; attempt++ {
		name, err := uniqueRootName(root, dir, prefix)
		if err != nil {
			return "", nil, err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return name, f, nil
		}
		if !os.IsExist(err) {
			return "", nil, err
		}
	}
	return "", nil, fmt.Errorf("failed to create a unique temp file")
}

func uniqueRootName(root *os.Root, dir, prefix string) (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	name := prefix + hex.EncodeToString(buf[:])
	if dir != "." && dir != "" {
		name = filepath.Join(dir, name)
	}
	if _, err := root.Lstat(name); err == nil {
		return uniqueRootName(root, dir, prefix)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return name, nil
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

func copyTree(src, dst string) error {
	srcRoot, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = srcRoot.Close() }()
	dstRoot, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = dstRoot.Close() }()
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			return dstRoot.MkdirAll(rel, 0o750)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if !loadableName(entry.Name()) {
				return nil
			}
			target, err := srcRoot.Readlink(rel)
			if err != nil {
				return err
			}
			if parent := filepath.Dir(rel); parent != "." {
				if err := dstRoot.MkdirAll(parent, 0o750); err != nil {
					return err
				}
			}
			return dstRoot.Symlink(target, rel)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		body, err := srcRoot.ReadFile(rel)
		if err != nil {
			return err
		}
		if parent := filepath.Dir(rel); parent != "." {
			if err := dstRoot.MkdirAll(parent, 0o750); err != nil {
				return err
			}
		}
		// #nosec G306 - 0644 is standard for config files, umask applies
		return dstRoot.WriteFile(rel, body, 0o644)
	})
}

func leftoverFiles(dir string, rendered map[string][]byte) []string {
	var out []string
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if _, planned := rendered[rel]; !planned {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	if out == nil {
		return []string{}
	}
	return out
}

func loadableLeftovers(leftovers []string) []string {
	var out []string
	for _, rel := range leftovers {
		if loadableName(filepath.Base(rel)) {
			out = append(out, rel)
		}
	}
	return out
}

func loadableName(name string) bool {
	return strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".json")
}

func sortedKeys(files map[string][]byte) []string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
