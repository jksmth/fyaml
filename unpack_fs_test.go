package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnpack_DestinationMustBeEmpty(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("error = %v, want ErrDestinationNotEmpty", err)
	}
	want := "destination " + dest + " is not empty: choose an empty or new folder"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err, want)
	}
	if _, err := os.Stat(filepath.Join(dest, "@.yml")); err == nil {
		t.Fatal("unpack wrote into a non-empty dest")
	}

	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, DryRun: true, Split: []string{"jobs"}})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("dry-run on a non-empty dest: %v, want ErrDestinationNotEmpty", err)
	}

	emptyDest := unpackDest(t)
	result, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: emptyDest, DryRun: true, Split: []string{"jobs"}})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if result.Tree() == "" || result.Summary() == "" {
		t.Fatal("dry-run should return tree and summary")
	}
	if _, err := os.Stat(emptyDest); err == nil {
		t.Fatal("dry-run wrote files")
	}

	if err := os.MkdirAll(emptyDest, 0o750); err != nil {
		t.Fatal(err)
	}
	unpackTo(t, file, emptyDest, UnpackOptions{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(emptyDest, "jobs", "build.yml")); err != nil {
		t.Fatalf("empty dest should accept a write: %v", err)
	}
}

func TestUnpack_RefusesSymlinkedDestination(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	outside := t.TempDir()
	dest := unpackDest(t)
	if err := os.Symlink(outside, dest); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	for _, dir := range []string{dest, dest + string(filepath.Separator)} {
		_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dir})
		if err == nil || !strings.Contains(err.Error(), "is a symlink") {
			t.Errorf("Dir %q: err = %v, want a symlink error", dir, err)
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("unpack wrote through the symlink: %v, %v", entries, err)
	}
}

func TestUnpack_DryRunDestinationChecks(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	asFile := filepath.Join(t.TempDir(), "dest")
	if err := os.WriteFile(asFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: asFile, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("dry-run dest file: %v", err)
	}
}

func TestUnpack_FailedWriteKeepsExistingFiles(t *testing.T) {
	// A file that appears after the destination check stops the write. Only what
	// this run created is removed.
	dir := unpackDest(t)
	if err := os.MkdirAll(filepath.Join(dir, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "jobs", "build.yml")
	if err := os.WriteFile(existing, []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := writeUnpackTree(dir, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"env/a.yml":      []byte("x: 1\n"),
		"jobs/build.yml": []byte("new: true\n"),
		"jobs/test.yml":  []byte("y: 2\n"),
	})
	if !errors.Is(err, os.ErrExist) || !strings.Contains(err.Error(), "jobs/build.yml") {
		t.Fatalf("err = %v, want an exists error naming jobs/build.yml", err)
	}
	body, readErr := os.ReadFile(existing)
	if readErr != nil || string(body) != "old: true\n" {
		t.Fatalf("existing file = %q, %v", body, readErr)
	}
	var left []string
	walkErr := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, path)
		left = append(left, filepath.ToSlash(rel))
		return err
	})
	if got := strings.Join(left, " "); walkErr != nil || got != ". jobs jobs/build.yml" {
		t.Fatalf("left behind %q, %v", got, walkErr)
	}
}
