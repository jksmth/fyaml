package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnpack_DestinationSentinels(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")

	notEmpty := t.TempDir()
	if err := os.WriteFile(filepath.Join(notEmpty, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: notEmpty})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("not empty: %v", err)
	}

	asFile := filepath.Join(t.TempDir(), "dest")
	if err := os.WriteFile(asFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: asFile, DryRun: true})
	if !errors.Is(err, ErrDestinationNotDir) {
		t.Fatalf("not dir: %v", err)
	}

	outside := t.TempDir()
	dest := unpackDest(t)
	if err := os.Symlink(outside, dest); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest})
	if !errors.Is(err, ErrDestinationSymlink) {
		t.Fatalf("symlink: %v", err)
	}
}
