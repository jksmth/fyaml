package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYAML12Directive_Issue128(t *testing.T) {
	restorePackFlags(t)

	write := func(t *testing.T, dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	const doc = "%YAML 1.2\n---\nname: svc\nport: 80\n"
	const want = "name: svc\nport: 80\n"

	t.Run("preserve and canonical", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "svc.yml", doc)
		for _, mode := range []string{"preserve", "canonical"} {
			stdout, stderr, err := execRoot(t, []string{dir, "--mode", mode})
			if err != nil {
				t.Fatalf("%s: %v\n%s", mode, err, stderr)
			}
			if stdout != want {
				t.Fatalf("%s output = %q", mode, stdout)
			}
			if strings.Contains(stderr, "incompatible YAML document") {
				t.Fatalf("%s stderr = %s", mode, stderr)
			}
		}
	})

	t.Run("anchors", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "svc.yml", doc)
		stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve", "--enable-anchors"})
		if err != nil {
			t.Fatalf("anchors: %v\n%s", err, stderr)
		}
		if stdout != want {
			t.Fatalf("anchors output = %q", stdout)
		}
	})

	t.Run("includes in both files", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "pack")
		if err := os.Mkdir(pack, 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, pack, "svc.yml", "%YAML 1.2\n---\nname: svc\nextra: !include ../piece.yml\n")
		write(t, root, "piece.yml", "%YAML 1.2\n---\nport: 80\n")
		stdout, stderr, err := execRoot(t, []string{pack, "--enable-includes", "--chroot", root, "--mode", "canonical"})
		if err != nil {
			t.Fatalf("includes: %v\n%s", err, stderr)
		}
		wantInc := "extra:\n  port: 80\nname: svc\n"
		if stdout != wantInc {
			t.Fatalf("includes output = %q", stdout)
		}
	})

	t.Run("tag line", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "svc.yml", "%TAG !e! tag:example.com,2000:app/\n%YAML 1.2\n---\nname: svc\nport: 80\n")
		stdout, stderr, err := execRoot(t, []string{dir, "--mode", "canonical"})
		if err != nil {
			t.Fatalf("tag: %v\n%s", err, stderr)
		}
		if stdout != want {
			t.Fatalf("tag output = %q", stdout)
		}
	})

	t.Run("1.3 warns and packs", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "svc.yml", "%YAML 1.3\n---\nname: svc\nport: 80\n")
		stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve"})
		if err != nil {
			t.Fatalf("1.3: %v\n%s", err, stderr)
		}
		if stdout != want {
			t.Fatalf("1.3 output = %q", stdout)
		}
		if !strings.Contains(stderr, "[WARN]") || !strings.Contains(stderr, "declares %YAML 1.3") || !strings.Contains(stderr, "fyaml parses it as YAML 1.2") || !strings.Contains(stderr, "svc.yml") {
			t.Fatalf("stderr = %s", stderr)
		}
	})

	t.Run("2.0 names the version", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "svc.yml", "%YAML 2.0\n---\nname: svc\n")
		_, stderr, err := execRoot(t, []string{dir, "--mode", "preserve"})
		if err == nil {
			t.Fatal("expected an error")
		}
		msg := err.Error() + stderr
		if !strings.Contains(msg, "svc.yml") || !strings.Contains(msg, "unsupported %YAML 2.0") || strings.Contains(msg, "incompatible YAML document") {
			t.Fatalf("error = %s\nstderr = %s", err, stderr)
		}
	})
}
