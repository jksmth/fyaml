//go:build unix

package filetree

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSymlink_SkipNonRegular(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "ok.yml"), "ok: true\n")
	fifo := filepath.Join(dir, "fifo.yml")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	mustSymlink(t, "/dev/null", filepath.Join(dir, "null.yml"))
	mustSymlink(t, fifo, filepath.Join(dir, "pipe.yml"))

	tree, err := NewTree(dir)
	assertNoError(t, err)
	if findNodeByName(t, tree, "fifo.yml") != nil {
		t.Error("fifo was included in the tree")
	}
	if findNodeByName(t, tree, "null.yml") != nil {
		t.Error("symlink to a device was included in the tree")
	}
	if findNodeByName(t, tree, "pipe.yml") != nil {
		t.Error("symlink to a fifo was included in the tree")
	}

	got, err := packMap(t, dir, &Options{PackDir: dir})
	assertNoError(t, err)
	if got["ok"] != true {
		t.Fatalf("ok = %#v, full %#v", got["ok"], got)
	}
	if len(got) != 1 {
		t.Fatalf("non-regular files were packed: %#v", got)
	}

	// Read-time backstop: a symlink to a device contributes nothing.
	info, err := os.Lstat(filepath.Join(dir, "null.yml"))
	assertNoError(t, err)
	node := &Node{FullPath: filepath.Join(dir, "null.yml"), Info: info, Parent: &Node{FullPath: dir}}
	buf, err := node.readPackFile(&Options{PackDir: dir})
	assertNoError(t, err)
	if buf != nil {
		t.Errorf("device symlink read = %q", buf)
	}
	// prepareYAMLBuffer treats a skipped non-regular target as an empty file.
	prepared, _, err := node.prepareYAMLBuffer(&Options{PackDir: dir})
	assertNoError(t, err)
	if prepared != nil {
		t.Errorf("prepareYAMLBuffer = %q, want nil", prepared)
	}

	fifoInfo, err := os.Lstat(fifo)
	assertNoError(t, err)
	fifoNode := &Node{FullPath: fifo, Info: fifoInfo, Parent: &Node{FullPath: dir}}
	buf, err = fifoNode.readPackFile(&Options{PackDir: dir})
	assertNoError(t, err)
	if buf != nil {
		t.Errorf("fifo read = %q", buf)
	}
}

func TestSymlink_UnsearchableTarget(t *testing.T) {
	skipSymlinks(t)
	dir := t.TempDir()
	hidden := filepath.Join(dir, "hidden")
	if err := os.Mkdir(hidden, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(hidden, "t")
	mustWrite(t, target, "x")
	link := filepath.Join(dir, "link.yml")
	mustSymlink(t, target, link)
	if err := os.Chmod(hidden, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(hidden, 0o700) })

	_, _, _, err := resolveSymlinkChain(link)
	if err == nil {
		t.Fatal("expected an error resolving a link whose target directory is not searchable")
	}
}
