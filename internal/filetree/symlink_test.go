package filetree

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func skipSymlinks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink %s -> %s: %v", link, target, err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func packMap(t *testing.T, dir string, opts *Options) (map[interface{}]interface{}, error) {
	t.Helper()
	tree, err := NewTree(dir)
	if err != nil {
		return nil, err
	}
	if tree == nil {
		return map[interface{}]interface{}{}, nil
	}
	if opts == nil {
		opts = &Options{}
	}
	result, err := tree.Marshal(opts)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return map[interface{}]interface{}{}, nil
	}
	return asMapShared(t, result), nil
}

func TestSymlink_InsideTargetPacks(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "sub", "real-name.yml"), "from: inside\n")
	mustSymlink(t, "real-name.yml", filepath.Join(dir, "sub", "alias.yml"))
	// A root-level link keeps the link name as its key.
	mustWrite(t, filepath.Join(dir, "payload.txt"), "from: linked\n")
	mustSymlink(t, "payload.txt", filepath.Join(dir, "link.yml"))

	got, err := packMap(t, dir, &Options{PackDir: dir})
	assertNoError(t, err)

	sub := asMapShared(t, got["sub"])
	alias := asMapShared(t, sub["alias"])
	if alias["from"] != "inside" {
		t.Errorf("alias content = %#v, want from: inside", alias)
	}
	real := asMapShared(t, sub["real-name"])
	if real["from"] != "inside" {
		t.Errorf("real-name content = %#v", real)
	}
	link := asMapShared(t, got["link"])
	if link["from"] != "linked" {
		t.Errorf("root link key = %#v, want from: linked under key link", got["link"])
	}
	if _, merged := got["from"]; merged {
		t.Error("root symlink merged into the root document; the link name should be the key")
	}
}

func TestSymlink_ChainInsidePacks(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "sub", "real.yml"), "from: chain\n")
	mustSymlink(t, "real.yml", filepath.Join(dir, "sub", "mid"))
	mustSymlink(t, "mid", filepath.Join(dir, "sub", "chain.yml"))

	// Empty PackDir uses the tree root, covering that fallback.
	got, err := packMap(t, dir, &Options{})
	assertNoError(t, err)
	sub := asMapShared(t, got["sub"])
	chain := asMapShared(t, sub["chain"])
	if chain["from"] != "chain" {
		t.Fatalf("chain content = %#v, want from: chain", chain)
	}
	if _, ok := sub["mid"]; ok {
		t.Error("intermediate link mid should be skipped (no yaml extension)")
	}
}

func TestSymlink_OutsideTargetErrors(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "fyaml-secret.yml")
	mustWrite(t, secret, "secret: outside-tree\n")
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")
	mustSymlink(t, secret, filepath.Join(dir, "leak.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink leak.yml points outside the pack directory ("+secret+")")
	assertErrorContains(t, err, "--follow-external-symlinks")
}

func TestSymlink_NestedOutsideNamesRelativeLink(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.yml")
	mustWrite(t, secret, "secret: nested\n")
	if err := os.MkdirAll(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, secret, filepath.Join(dir, "nested", "leak.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink nested/leak.yml points outside the pack directory")
	assertErrorContains(t, err, secret)
}

func TestSymlink_OutsideTargetPacksWithFlag(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "fyaml-secret.yml")
	mustWrite(t, secret, "secret: outside-tree\n")
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")
	mustSymlink(t, secret, filepath.Join(dir, "leak.yml"))

	got, err := packMap(t, dir, &Options{PackDir: dir, FollowExternalSymlinks: true})
	assertNoError(t, err)
	if got["ok"] != true {
		t.Errorf("ok = %#v", got["ok"])
	}
	leak := asMapShared(t, got["leak"])
	if leak["secret"] != "outside-tree" {
		t.Errorf("leak = %#v, want secret: outside-tree", leak)
	}
}

func TestSymlink_DanglingNamesTheLink(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-target.yml")
	mustSymlink(t, missing, filepath.Join(dir, "gone.yml"))
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink gone.yml is broken: target "+missing+" does not exist")
}

func TestSymlink_DanglingChainNamesTheLink(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "no-such.yml")
	mustSymlink(t, missing, filepath.Join(dir, "mid"))
	mustSymlink(t, "mid", filepath.Join(dir, "gone.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink gone.yml is broken: target "+missing+" does not exist")
}

func TestSymlink_DanglingStillErrorsWithFlag(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.yml")
	mustSymlink(t, missing, filepath.Join(dir, "gone.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir, FollowExternalSymlinks: true})
	assertErrorContains(t, err, "symlink gone.yml is broken: target "+missing+" does not exist")
}

func TestSymlink_TextAndDotNamesSkipped(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "txt.yml"), "secret: leaked-txt\n")
	mustWrite(t, filepath.Join(outside, "dot.yml"), "secret: leaked-dot\n")
	mustWrite(t, filepath.Join(dir, "keep.yml"), "marker: present\n")
	mustSymlink(t, filepath.Join(outside, "txt.yml"), filepath.Join(dir, "notes.txt"))
	mustSymlink(t, filepath.Join(outside, "dot.yml"), filepath.Join(dir, ".secret.yml"))

	got, err := packMap(t, dir, &Options{PackDir: dir})
	assertNoError(t, err)
	if got["marker"] != "present" {
		t.Fatalf("marker = %#v", got["marker"])
	}
	if got["secret"] != nil || got["notes"] != nil {
		t.Fatalf("skipped links were packed: %#v", got)
	}
	if len(got) != 1 {
		t.Fatalf("packed keys = %#v, want only marker", got)
	}
}

func TestSymlink_DirectorySymlinkNotFollowed(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "secret.yml"), "secret: leaked\n")
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")
	mustSymlink(t, outside, filepath.Join(dir, "linked"))
	// A yaml-named directory symlink must not be read as a file.
	mustSymlink(t, outside, filepath.Join(dir, "linked.yml"))

	got, err := packMap(t, dir, &Options{PackDir: dir})
	assertNoError(t, err)
	if got["ok"] != true {
		t.Errorf("ok = %#v", got["ok"])
	}
	if got["secret"] != nil || got["linked"] != nil {
		t.Fatalf("directory symlink was followed: %#v", got)
	}
}

func TestSymlink_PackRootViaSymlinkedParent(t *testing.T) {
	skipSymlinks(t)
	base := t.TempDir()
	realParent := filepath.Join(base, "real-parent")
	pack := filepath.Join(realParent, "pack")
	mustWrite(t, filepath.Join(pack, "inside.yml"), "from_relative: yes\n")
	mustWrite(t, filepath.Join(pack, "payload.txt"), "from_absolute: yes\n")
	mustSymlink(t, "inside.yml", filepath.Join(pack, "rel.yml"))
	via := filepath.Join(base, "via")
	mustSymlink(t, realParent, via)
	// Absolute target uses the real directory while the pack path goes through via.
	mustSymlink(t, filepath.Join(pack, "payload.txt"), filepath.Join(pack, "abs.yml"))

	packVia := filepath.Join(via, "pack")
	got, err := packMap(t, packVia, &Options{PackDir: packVia})
	assertNoError(t, err)
	if got["from_relative"] != "yes" {
		t.Errorf("from_relative = %#v", got["from_relative"])
	}
	abs := asMapShared(t, got["abs"])
	if abs["from_absolute"] != "yes" {
		t.Fatalf("absolute inside link = %#v, full %#v", got["abs"], got)
	}
	rel := asMapShared(t, got["rel"])
	if rel["from_relative"] != "yes" {
		t.Errorf("relative link = %#v", rel)
	}
}

func TestSymlink_Cycle(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	mustSymlink(t, "loop.yml", filepath.Join(dir, "loop.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink loop.yml is broken: symlink cycle")
}

func TestSymlink_HopLimit(t *testing.T) {
	skipSymlinks(t)
	orig := symlinkHopLimit
	symlinkHopLimit = 1
	t.Cleanup(func() { symlinkHopLimit = orig })

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "real.yml"), "from: deep\n")
	mustSymlink(t, "real.yml", filepath.Join(dir, "deep.yml"))

	_, err := packMap(t, dir, &Options{PackDir: dir})
	assertErrorContains(t, err, "symlink deep.yml is broken: too many levels of symbolic links")
}

func TestSymlink_ReadErrorsAndHelpers(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")
	info, err := os.Lstat(filepath.Join(dir, "ok.yml"))
	assertNoError(t, err)

	// Removed file.
	gone := &Node{FullPath: filepath.Join(dir, "gone.yml"), Info: info, Parent: &Node{FullPath: dir}}
	_, err = gone.readPackFile(&Options{PackDir: dir})
	assertErrorContains(t, err, "failed to read file")

	// Regular file whose path is outside the pack directory.
	outside := t.TempDir()
	outFile := filepath.Join(outside, "x.yml")
	mustWrite(t, outFile, "k: v\n")
	outInfo, err := os.Lstat(outFile)
	assertNoError(t, err)
	node := &Node{FullPath: outFile, Info: outInfo, Parent: &Node{FullPath: dir}}
	_, err = node.readPackFile(&Options{PackDir: dir})
	assertErrorContains(t, err, "path escapes the pack directory")

	// Link name falls back to the file name when it is not inside the pack dir.
	if node.packRelPath(&Options{PackDir: dir}) != outInfo.Name() {
		t.Errorf("packRelPath = %s, want %s", node.packRelPath(&Options{PackDir: dir}), outInfo.Name())
	}

	// Unreadable regular file with the opt-in flag uses a plain read.
	if err := os.Chmod(outFile, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(outFile, 0o600) })
	_, err = node.readPackFile(&Options{PackDir: dir, FollowExternalSymlinks: true})
	assertErrorContains(t, err, "failed to read file")

	// Unreadable symlink target with the flag set.
	readable := filepath.Join(dir, "secret-target.yml")
	mustWrite(t, readable, "secret: x\n")
	link := filepath.Join(dir, "secret.yml")
	mustSymlink(t, readable, link)
	if err := os.Chmod(readable, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readable, 0o600) })
	linkInfo, err := os.Lstat(link)
	assertNoError(t, err)
	linkNode := &Node{FullPath: link, Info: linkInfo, Parent: &Node{FullPath: dir}}
	_, err = linkNode.readPackFile(&Options{PackDir: dir, FollowExternalSymlinks: true})
	assertErrorContains(t, err, "failed to read file")

	_, err = readWithinPack(filepath.Join(dir, "no-such-root"), "ok.yml", "ok.yml")
	assertErrorContains(t, err, "failed to open pack directory")

	_, _, err = realPaths(filepath.Join(dir, "missing-root"), filepath.Join(dir, "ok.yml"))
	assertErrorContains(t, err, "resolve pack directory")
	_, _, err = realPaths(dir, filepath.Join(dir, "missing-target"))
	assertErrorContains(t, err, "resolve symlink target")

	rel, inside := relativeInside(dir, filepath.Join(dir, "ok.yml"))
	if !inside || rel != "ok.yml" {
		t.Errorf("relativeInside inside = %v, rel = %s", inside, rel)
	}
	if _, inside := relativeInside(dir, filepath.Join(outside, "x.yml")); inside {
		t.Error("relativeInside reported an outside path as inside")
	}

	// Resolving a path that is not there reports the missing target.
	_, missing, _, err := resolveSymlinkChain(filepath.Join(dir, "not-here"))
	if err != nil {
		t.Fatal(err)
	}
	if missing != filepath.Join(dir, "not-here") {
		t.Errorf("missing = %s", missing)
	}

	// Pack directory disappears before the resolved target is checked.
	okLink := filepath.Join(dir, "ok-link.yml")
	mustSymlink(t, "ok.yml", okLink)
	okLinkInfo, err := os.Lstat(okLink)
	assertNoError(t, err)
	okLinkNode := &Node{FullPath: okLink, Info: okLinkInfo, Parent: &Node{FullPath: dir}}
	_, err = okLinkNode.readPackFile(&Options{PackDir: filepath.Join(dir, "missing-pack-root")})
	assertErrorContains(t, err, "resolve pack directory")

	origReadlink := readlinkFn
	readlinkFn = func(string) (string, error) { return "", errors.New("readlink failed") }
	t.Cleanup(func() { readlinkFn = origReadlink })
	_, _, _, err = resolveSymlinkChain(okLink)
	assertErrorContains(t, err, "readlink failed")

	// A regular file resolves to itself.
	resolved, missing, st, err := resolveSymlinkChain(filepath.Join(dir, "ok.yml"))
	assertNoError(t, err)
	if missing != "" || resolved != filepath.Join(dir, "ok.yml") || st == nil || !st.Mode().IsRegular() {
		t.Errorf("resolved regular file = %s missing %s info %v", resolved, missing, st)
	}
}
