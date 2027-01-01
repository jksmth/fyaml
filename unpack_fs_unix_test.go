//go:build unix

package fyaml

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func fileIdentity(t *testing.T, path string) (os.FileMode, uint64) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("stat did not return a unix identity")
	}
	return info.Mode().Perm(), st.Ino
}

func TestUnpack_RefuseFIFODestination(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := unpackDest(t)
	if err := os.MkdirAll(filepath.Join(dest, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dest, "jobs", "build.yml")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if err == nil || !strings.Contains(err.Error(), "jobs/build.yml") || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("error = %v", err)
	}
	info, statErr := os.Lstat(fifo)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatal("FIFO was replaced")
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("dry-run should report the same FIFO error, got %v", err)
	}
}

func TestUnpack_ForceRollback(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	blocked := unpackDest(t)
	if err := os.MkdirAll(filepath.Join(blocked, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: blocked, Split: []string{"jobs"}, Force: true})
	if err == nil {
		t.Fatal("planned path that is a directory should fail")
	}
	wantDir := "cannot write jobs/build.yml: a directory with that name already exists in " + blocked
	if err.Error() != wantDir {
		t.Errorf("error = %q, want %q", err, wantDir)
	}
	if strings.Contains(err.Error(), "fyaml-unpack-") {
		t.Errorf("error leaked a temp path: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(blocked, "@.yml")); statErr == nil {
		t.Fatal("failed write left a file created in this run")
	}
	if _, statErr := os.Stat(filepath.Join(blocked, "jobs", "build.yml")); statErr != nil {
		t.Fatal("pre-existing directory was removed")
	}

	dir := unpackDest(t)
	if err := os.MkdirAll(filepath.Join(dir, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "@.yml")
	if err := os.WriteFile(path, []byte("name: old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	beforeMode, beforeIno := fileIdentity(t, path)
	_, err = writeUnpackTree(dir, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"jobs/build.yml": []byte("x: 1\n"),
		"jobs/test.yml":  []byte("y: 2\n"),
	}, true)
	if err == nil {
		t.Fatal("write onto a directory should fail")
	}
	body, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != "name: old\n" {
		t.Fatalf("rollback did not restore overwritten @.yml: %s", body)
	}
	afterMode, afterIno := fileIdentity(t, path)
	if afterMode != beforeMode || afterMode != 0o644 {
		t.Fatalf("rollback changed mode from %v to %v", beforeMode, afterMode)
	}
	if afterIno != beforeIno {
		t.Fatalf("rollback changed inode from %d to %d", beforeIno, afterIno)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "jobs", "test.yml")); statErr == nil {
		t.Fatal("rollback left a file created in this run")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "jobs")); statErr != nil {
		t.Fatal("rollback removed a directory this run did not create")
	}
}
