package unpack_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/testutil"
	"github.com/jksmth/fyaml/v2/internal/unpack"
)

func TestUnpack_DestinationMustBeEmpty(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: dest}))
	if !errors.Is(err, unpack.ErrDestinationNotEmpty) {
		t.Fatalf("error = %v, want ErrDestinationNotEmpty", err)
	}
	if !strings.Contains(err.Error(), "is not empty: choose an empty or new folder") {
		t.Fatalf("error = %v, want a not-empty destination error", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "@.yml")); err == nil {
		t.Fatal("unpack wrote into a non-empty dest")
	}

	_, err = unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: dest, DryRun: true, Split: []string{"jobs"}}))
	if !errors.Is(err, unpack.ErrDestinationNotEmpty) {
		t.Fatalf("dry-run on a non-empty dest: %v, want ErrDestinationNotEmpty", err)
	}

	emptyDest := testutil.Dest(t)
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: emptyDest, DryRun: true, Split: []string{"jobs"}}))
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
	unpackTo(t, file, emptyDest, unpack.Options{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(emptyDest, "jobs", "build.yml")); err != nil {
		t.Fatalf("empty dest should accept a write: %v", err)
	}
}

func TestUnpack_RefusesSymlinkedDestination(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	outside := t.TempDir()
	dest := testutil.Dest(t)
	if err := os.Symlink(outside, dest); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	for _, dir := range []string{dest, dest + string(filepath.Separator)} {
		_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: dir}))
		if !errors.Is(err, unpack.ErrDestinationSymlink) {
			t.Errorf("Dir %q: err = %v, want ErrDestinationSymlink", dir, err)
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("unpack wrote through the symlink: %v, %v", entries, err)
	}
}

func TestUnpack_DryRunDestinationChecks(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	asFile := filepath.Join(t.TempDir(), "dest")
	if err := os.WriteFile(asFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: asFile, DryRun: true}))
	if !errors.Is(err, unpack.ErrDestinationNotDir) {
		t.Fatalf("dry-run dest file: %v, want ErrDestinationNotDir", err)
	}
}

func TestUnpack_FailedWriteKeepsExistingFiles(t *testing.T) {
	dir := testutil.Dest(t)
	if err := os.MkdirAll(filepath.Join(dir, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "jobs", "build.yml")
	if err := os.WriteFile(existing, []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := unpack.WriteDest(dir, map[string][]byte{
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

func TestUnpack_SelfCheckFailureHook(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	dest := testutil.Dest(t)
	unpack.SetAfterTempWrite(func(tempDir string) {
		_ = os.WriteFile(filepath.Join(tempDir, "jobs", "build.yml"), []byte("x: 99\n"), 0o600)
	})
	t.Cleanup(func() { unpack.SetAfterTempWrite(nil) })
	_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: dest, Split: []string{"jobs"}}))
	if !errors.Is(err, unpack.ErrUnpackSelfCheck) {
		t.Fatalf("error = %v, want ErrUnpackSelfCheck", err)
	}
	if !strings.Contains(err.Error(), "first differing line") {
		t.Errorf("error should name the first differing line: %v", err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("self-check failure wrote the destination")
	}
}

func TestUnpack_CanceledDuringSelfCheck(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	unpack.SetAfterTempWrite(func(string) { cancel() })
	t.Cleanup(func() { unpack.SetAfterTempWrite(nil) })

	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	_, err := unpack.Unpack(ctx, withPack(unpack.Options{File: file, Dir: testutil.Dest(t)}))
	if !errors.Is(err, context.Canceled) || errors.Is(err, unpack.ErrUnpackSelfCheck) {
		t.Fatalf("err = %v, want only context.Canceled", err)
	}
}
