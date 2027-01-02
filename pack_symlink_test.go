package fyaml_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_SymlinkOutsideAndFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "fyaml-secret.yml")
	if err := os.WriteFile(secret, []byte("secret: outside-tree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ok.yml"), []byte("ok: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "leak.yml")); err != nil {
		t.Fatal(err)
	}

	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err == nil {
		t.Fatal("expected outside symlink to fail")
	}
	if !strings.Contains(err.Error(), "symlink leak.yml points outside the pack directory ("+secret+")") {
		t.Errorf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "--follow-external-symlinks") {
		t.Errorf("error = %v", err)
	}

	opts := fyaml.PackOptions{Dir: dir, FollowExternalSymlinks: true}
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() with FollowExternalSymlinks: %v", err)
	}
	text := string(result)
	if !strings.Contains(text, "secret: outside-tree") || !strings.Contains(text, "ok: true") {
		t.Fatalf("packed output:\n%s", text)
	}
}

func TestPack_SymlinkDangling(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.yml")
	if err := os.Symlink(missing, filepath.Join(dir, "gone.yml")); err != nil {
		t.Fatal(err)
	}
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err == nil {
		t.Fatal("expected dangling symlink to fail")
	}
	want := "symlink gone.yml is broken: target " + missing + " does not exist"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want substring %s", err, want)
	}
}

func TestPack_SymlinkViaSymlinkedParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
	base := t.TempDir()
	pack := filepath.Join(base, "real-parent", "pack")
	if err := os.MkdirAll(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "inside.yml"), []byte("from_relative: yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(pack, "payload.txt")
	if err := os.WriteFile(payload, []byte("from_absolute: yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(payload, filepath.Join(pack, "abs.yml")); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(base, "via")
	if err := os.Symlink(filepath.Join(base, "real-parent"), via); err != nil {
		t.Fatal(err)
	}

	result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: filepath.Join(via, "pack")})
	if err != nil {
		t.Fatalf("Pack() via symlinked parent: %v", err)
	}
	text := string(result)
	if !strings.Contains(text, "from_relative:") || !strings.Contains(text, "from_absolute:") {
		t.Fatalf("packed output:\n%s", text)
	}
}

func TestPack_FollowExternalSymlinksDoesNotAffectIncludes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.yml")
	if err := os.WriteFile(secret, []byte("secret: outside-tree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "leak.yml")); err != nil {
		t.Fatal(err)
	}
	item := "config: !include leak.yml\n"
	if err := os.WriteFile(filepath.Join(dir, "item.yml"), []byte(item), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
		Dir:                    dir,
		FollowExternalSymlinks: true,
	})
	if err == nil {
		t.Fatal("expected !include of an outside symlink to fail")
	}
	if !strings.Contains(err.Error(), `cannot include "leak.yml"`) {
		t.Errorf("include error = %v", err)
	}
}
