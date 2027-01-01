package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnpack_DestForceAndDryRun(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("error = %v, want ErrDestinationNotEmpty", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "@.yml")); err == nil {
		t.Fatal("unpack wrote into a non-empty dest without --force")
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

	if err := os.MkdirAll(filepath.Join(dest, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "jobs", "build.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	forced, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Force: true, Split: []string{"jobs"}})
	if err != nil {
		t.Fatalf("force: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build.yml")); err != nil {
		t.Errorf("force did not write: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "keep.txt")); err != nil {
		t.Errorf("force deleted an existing file: %v", err)
	}
	if len(forced.Overwritten) != 1 || forced.Overwritten[0] != "jobs/build.yml" {
		t.Errorf("Overwritten = %v, want [jobs/build.yml]", forced.Overwritten)
	}
	if len(forced.LeftInPlace) != 1 || forced.LeftInPlace[0] != "keep.txt" {
		t.Errorf("LeftInPlace = %v, want [keep.txt]", forced.LeftInPlace)
	}
	if !strings.Contains(forced.Summary(), "overwrote jobs/build.yml") {
		t.Errorf("summary missing overwrite:\n%s", forced.Summary())
	}
	if !strings.Contains(forced.Summary(), "left in place keep.txt") {
		t.Errorf("summary missing leftover:\n%s", forced.Summary())
	}
}

func TestUnpack_ForceMergedView(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	dest := unpackDest(t)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "notes.yml"), []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("leftover yaml should fail self-check, got %v", err)
	}
	if !strings.Contains(err.Error(), "notes.yml") {
		t.Errorf("error should name the leftover: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "jobs")); statErr == nil {
		t.Fatal("failed force unpack wrote planned files")
	}

	if err := os.Remove(filepath.Join(dest, "notes.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "payload.txt"), []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("payload.txt", filepath.Join(dest, "extra.yml")); err != nil {
		t.Fatal(err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("loadable leftover symlink should fail self-check, got %v", err)
	}

	outside := filepath.Join(t.TempDir(), "outside.yml")
	if err := os.WriteFile(outside, []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest2 := unpackDest(t)
	if err := os.MkdirAll(dest2, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest2, "extra.yml")); err != nil {
		t.Fatal(err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest2, Split: []string{"jobs"}, Force: true})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("outside symlink error = %v, want ErrUnpackSelfCheck", err)
	}
}

func TestUnpack_ForceRefusesDestinationSymlink(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	outside := t.TempDir()
	dest := unpackDest(t)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "jobs")); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlinked destination directory should fail, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "build.yml")); statErr == nil {
		t.Fatal("unpack wrote through a destination directory symlink")
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("dry-run should report the same symlink error, got %v", err)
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

func TestUnpack_LeftoverTempNameDoesNotCollide(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := unpackDest(t)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, ".unpack-1"), []byte("crash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}, Force: true})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build.yml")); err != nil {
		t.Fatalf("unpack failed beside a leftover temp name: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dest, ".unpack-1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "crash\n" {
		t.Fatalf("leftover temp was replaced: %s", body)
	}
}

func TestUnpack_NoClobberWithoutForce(t *testing.T) {
	dir := unpackDest(t)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "@.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("new: true\n")}, false)
	if err == nil || !strings.Contains(err.Error(), "@.yml") {
		t.Fatalf("write without force should not clobber an existing file, got %v", err)
	}
	body, readErr := os.ReadFile(filepath.Join(dir, "@.yml"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != "old: true\n" {
		t.Fatalf("existing file was overwritten: %s", body)
	}
}

func TestUnpack_NoClobberLinkFallback(t *testing.T) {
	unpackLink = func(root *os.Root, oldname, newname string) error {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: os.ErrPermission}
	}
	t.Cleanup(func() { unpackLink = nil })

	dir := unpackDest(t)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("new: true\n")}, false); err != nil {
		t.Fatalf("fallback placement: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "new: true\n" {
		t.Fatalf("fallback wrote %q", body)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "@.yml" {
		t.Fatalf("fallback left extra files: %v", entries)
	}

	if err := os.WriteFile(filepath.Join(dir, "@.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("again: true\n")}, false)
	if err == nil || !strings.Contains(err.Error(), "@.yml") {
		t.Fatalf("fallback should still refuse an existing file, got %v", err)
	}
	body, err = os.ReadFile(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "old: true\n" {
		t.Fatalf("fallback overwritten an existing file: %s", body)
	}
}
