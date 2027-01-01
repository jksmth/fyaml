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
	"sort"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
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
		Files:         nonNilStrings(sortedKeys(rendered)),
		Splits:        nonNilSplits(plan.splits),
		Kept:          nonNilKept(plan.kept),
		RootReordered: plan.rootReordered,
		Reordered:     nonNilStrings(plan.reordered),
		Overwritten:   []string{},
		LeftInPlace:   []string{},
		emptyRoot:     plan.emptyRoot,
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
	dir := result.PackBack.Options.Dir
	var b strings.Builder
	for _, s := range result.Splits {
		fmt.Fprintf(&b, "split %s into %s\n", s.Path, strings.Join(splitSummaryNames(s.Files), ", "))
	}
	for _, k := range result.Kept {
		fmt.Fprintf(&b, "kept %s: %s\n", k.Path, k.Message)
	}
	if result.emptyRoot {
		fmt.Fprintf(&b, "empty map: wrote %s\n", emptyRootFile(result))
	}
	for _, path := range result.Reordered {
		fmt.Fprintf(&b, "%s: keys will be packed in file name order\n", path)
	}
	if result.RootReordered {
		fmt.Fprintf(&b, "top-level keys will be packed in file name order\n")
	}
	for _, path := range result.Overwritten {
		fmt.Fprintf(&b, "overwrote %s\n", path)
	}
	for _, path := range result.LeftInPlace {
		fmt.Fprintf(&b, "left in place %s\n", path)
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", dir, strings.Join(result.PackBack.Flags, " "))
	return b.String()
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
	got, err := Pack(ctx, packOpts)
	if err != nil {
		return nil, fmt.Errorf("%w: packing the planned tree: %v", ErrUnpackSelfCheck, err)
	}

	expectedOpts := packOpts
	expectedOpts.Dir = expectedDir
	want, err := Pack(ctx, expectedOpts)
	if err != nil {
		return nil, fmt.Errorf("%w: preserve-mode rendering of the input: %v", ErrUnpackSelfCheck, err)
	}

	if countLoadable(tmp) == 0 || countLoadable(expectedDir) == 0 {
		return nil, fmt.Errorf("%w: pack loaded no files", ErrUnpackSelfCheck)
	}
	if len(bytes.TrimSpace(want)) > 0 && len(bytes.TrimSpace(got)) == 0 {
		return nil, fmt.Errorf("%w: packed output is empty", ErrUnpackSelfCheck)
	}
	if bytes.Equal(got, want) || preserveEqualSplitOrder(got, want, plan.splitPaths, version) {
		// Canonical mode expands aliases, so it shows an alias that now reads a
		// different anchor of the same name.
		packOpts.Mode, expectedOpts.Mode = ModeCanonical, ModeCanonical
		if got, err = Pack(ctx, packOpts); err != nil {
			return nil, fmt.Errorf("%w: packing the planned tree in canonical mode: %v", ErrUnpackSelfCheck, err)
		}
		if want, err = Pack(ctx, expectedOpts); err != nil {
			return nil, fmt.Errorf("%w: canonical-mode rendering of the input: %v", ErrUnpackSelfCheck, err)
		}
		if bytes.Equal(got, want) {
			return leftovers, nil
		}
	}
	if blockers := loadableLeftovers(leftovers); len(blockers) > 0 {
		return nil, fmt.Errorf("%w: leftover files change the packed result: %s", ErrUnpackSelfCheck, strings.Join(blockers, ", "))
	}
	return nil, selfCheckDiff(got, want)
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

func preserveEqualSplitOrder(got, want []byte, splitPaths map[string]bool, version YAMLVersion) bool {
	g, err := loadUnpackDocument(got, "packed", version, nil)
	if err != nil {
		return false
	}
	w, err := loadUnpackDocument(want, "expected", version, nil)
	if err != nil {
		return false
	}
	return nodesEqualAt(g, w, "", splitPaths)
}

func nodesEqualAt(a, b *yaml.Node, path string, splitPaths map[string]bool) bool {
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
		if splitPaths == nil || splitPaths[path] {
			return mapsEqualIgnoreOrder(a, b, path, splitPaths)
		}
		return mapsEqualInOrder(a, b, path, splitPaths)
	}
	if len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !nodesEqualAt(a.Content[i], b.Content[i], path, splitPaths) {
			return false
		}
	}
	return true
}

func mapsEqualInOrder(a, b *yaml.Node, path string, splitPaths map[string]bool) bool {
	if len(a.Content) != len(b.Content) {
		return false
	}
	for i := 0; i+1 < len(a.Content); i += 2 {
		if !nodesEqualAt(a.Content[i], b.Content[i], path, splitPaths) {
			return false
		}
		child := childComparePath(path, a.Content[i])
		if !nodesEqualAt(a.Content[i+1], b.Content[i+1], child, splitPaths) {
			return false
		}
	}
	return true
}

func childComparePath(path string, key *yaml.Node) string {
	name := keyDisplay(key)
	if path == "" {
		return name
	}
	return path + "." + name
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

func mapsEqualIgnoreOrder(a, b *yaml.Node, path string, splitPaths map[string]bool) bool {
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
			child := childComparePath(path, a.Content[i])
			if nodesEqualAt(a.Content[i], b.Content[j], path, splitPaths) && nodesEqualAt(a.Content[i+1], b.Content[j+1], child, splitPaths) {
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
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to open destination %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	type staged struct {
		rel, dest, tmp, aside string
		created               bool
		overwritten           bool
	}
	var items []staged
	var createdDirs []string
	rollback := func() error {
		var restoreErr error
		dirs := map[string]bool{".": true}
		for i := range items {
			item := &items[i]
			dirs[filepath.Dir(item.dest)] = true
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
		for dir := range dirs {
			_ = syncRootDir(root, dir)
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
		if overwritten && force {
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
	dirs := map[string]bool{".": true}
	for i := range items {
		if err := placeStagedFile(root, items[i].tmp, items[i].dest, force); err != nil {
			return fail(fmt.Errorf("failed to write %s: %w", items[i].rel, err))
		}
		items[i].tmp = ""
		dirs[filepath.Dir(items[i].dest)] = true
		if items[i].overwritten {
			overwritten = append(overwritten, items[i].rel)
		}
	}
	for dir := range dirs {
		if err := syncRootDir(root, dir); err != nil {
			return fail(fmt.Errorf("failed to sync destination: %w", err))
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

func placeStagedFile(root *os.Root, tmp, dest string, force bool) error {
	if force {
		return root.Rename(tmp, dest)
	}
	if err := linkStagedFile(root, tmp, dest); err != nil {
		if os.IsExist(err) {
			return err
		}
		return copyStagedFileExclusive(root, tmp, dest)
	}
	return root.Remove(tmp)
}

func linkStagedFile(root *os.Root, tmp, dest string) error {
	if unpackLink != nil {
		return unpackLink(root, tmp, dest)
	}
	return root.Link(tmp, dest)
}

func copyStagedFileExclusive(root *os.Root, tmp, dest string) error {
	body, err := root.ReadFile(tmp)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(body); err != nil {
		_ = f.Close()
		_ = root.Remove(dest)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = root.Remove(dest)
		return err
	}
	if err := f.Close(); err != nil {
		_ = root.Remove(dest)
		return err
	}
	return root.Remove(tmp)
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

func syncRootDir(root *os.Root, dir string) error {
	if dir == "" {
		dir = "."
	}
	f, err := root.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil && !syncUnsupported(err) {
		return err
	}
	return nil
}

func syncUnsupported(err error) bool {
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EPERM) || errors.Is(err, errors.ErrUnsupported)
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

func countLoadable(dir string) int {
	n := 0
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if loadableName(info.Name()) {
			n++
		}
		return nil
	})
	return n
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
