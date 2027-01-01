package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI_AnchorsHelp(t *testing.T) {
	restorePackFlags(t)
	stdout, _, err := execRoot(t, []string{"--help"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "--anchors") ||
		!strings.Contains(stdout, "How far anchors are shared: document, file, folder or global (default)") {
		t.Fatalf("help missing --anchors text:\n%s", stdout)
	}
	if !strings.Contains(stdout, "--enable-anchors") ||
		!strings.Contains(stdout, "Alias for --anchors global; false is --anchors document") {
		t.Fatalf("help missing --enable-anchors alias:\n%s", stdout)
	}
}

func TestCLI_AnchorsAliasAndConflict(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"@anchors.yml": "defaults: &d\n  timeout: 30\n",
		"item.yml":     "cfg: *d\n",
	}, nil)

	for _, args := range [][]string{
		{dir, "--enable-anchors"},
		{dir, "--enable-anchors=true"},
		{dir, "--anchors", "global"},
		{dir, "--anchors", "global", "--enable-anchors"},
	} {
		resetPackFlags(t)
		stdout, _, err := execRoot(t, args)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if !strings.Contains(stdout, "timeout: 30") {
			t.Fatalf("%v stdout:\n%s", args, stdout)
		}
	}

	for _, args := range [][]string{
		{dir, "--enable-anchors=false"},
		{dir, "--no-enable-anchors"},
		{dir, "--anchors", "document", "--enable-anchors=false"},
		{dir, "--anchors", "document", "--no-enable-anchors"},
	} {
		resetPackFlags(t)
		_, _, err := execRoot(t, args)
		if err == nil || !strings.Contains(err.Error(), `unknown anchor "d"`) || strings.Contains(err.Error(), "YAML/JSON syntax error") {
			t.Fatalf("%v error = %v, want document scope", args, err)
		}
	}

	resetPackFlags(t)
	_, _, err := execRoot(t, []string{dir, "--anchors", "folder", "--enable-anchors"})
	if err == nil || !strings.Contains(err.Error(), "--anchors and --enable-anchors are set to different values") {
		t.Fatalf("conflict error = %v", err)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--anchors", "file"})
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "d"`) {
		t.Fatalf("file scope should not share anchors across files: %v", err)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--anchors", "nope"})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("unknown --anchors error = %v", err)
	}

	resetPackFlags(t)
	stdout, _, err := execRoot(t, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "timeout: 30") {
		t.Fatalf("default global stdout:\n%s", stdout)
	}
}

func TestCLI_AnchorsEnvAndConfig(t *testing.T) {
	restorePackFlags(t)
	work := t.TempDir()
	pack := filepath.Join(work, "pack")
	if err := os.Mkdir(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "@anchors.yml"), []byte("defaults: &d\n  timeout: 30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "item.yml"), []byte("cfg: *d\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	t.Setenv("FYAML_ANCHORS", "global")
	resetPackFlags(t)
	stdout, _, err := execRoot(t, []string{pack})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "timeout: 30") {
		t.Fatalf("env stdout:\n%s", stdout)
	}

	t.Setenv("FYAML_ANCHORS", "nope")
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("invalid env error = %v", err)
	}

	t.Setenv("FYAML_ANCHORS", "")
	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors: global\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{pack})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "timeout: 30") {
		t.Fatalf("config stdout:\n%s", stdout)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{pack, "--anchors", "document"})
	if err == nil {
		t.Fatalf("flag should override config, stdout:\n%s", stdout)
	}

	t.Setenv("FYAML_ANCHORS", "document")
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil {
		t.Fatal("env should override config")
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors: file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FYAML_ANCHORS", "")
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "d"`) {
		t.Fatalf("config file scope should not share across files: %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors: nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("invalid config error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("mode: preserve\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{pack})
	if err != nil {
		t.Fatalf("config without anchors should leave the default global scope: %v", err)
	}
	if !strings.Contains(stdout, "timeout: 30") {
		t.Fatalf("default stdout:\n%s", stdout)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{pack})
	if err != nil {
		t.Fatalf("empty config should leave the default global scope: %v", err)
	}
	if !strings.Contains(stdout, "timeout: 30") {
		t.Fatalf("empty config stdout:\n%s", stdout)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), "invalid config file") {
		t.Fatalf("invalid yaml config error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("- item\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), "expected a map") {
		t.Fatalf("non-map config error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors:\n  nested: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), "invalid anchors") {
		t.Fatalf("non-scalar anchors error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("anchors: global\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "fyaml.yml"), []byte("anchors: folder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), "multiple config files found") {
		t.Fatalf("multiple config error = %v", err)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack, "--anchors", "nope", "--enable-anchors"})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("invalid --anchors with alias error = %v", err)
	}

	if err := os.Remove(filepath.Join(work, "fyaml.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(work, ".fyaml.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, ".fyaml.yml"), 0o700); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{pack})
	if err == nil || !strings.Contains(err.Error(), "failed to read config file") {
		t.Fatalf("unreadable config error = %v", err)
	}
}
