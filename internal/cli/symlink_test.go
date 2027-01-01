package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRootCmd_FollowExternalSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}

	flag := rootCmd.Flags().Lookup("follow-external-symlinks")
	if flag == nil {
		t.Fatal("follow-external-symlinks flag should exist")
	}
	if flag.DefValue != "false" {
		t.Errorf("default = %s, want false", flag.DefValue)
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
	missing := filepath.Join(dir, "missing.yml")
	goneDir := t.TempDir()
	if err := os.Symlink(missing, filepath.Join(goneDir, "gone.yml")); err != nil {
		t.Fatal(err)
	}

	err := runPackWithFollow(t, dir, filepath.Join(t.TempDir(), "out.yml"), false)
	if err == nil {
		t.Fatal("expected outside symlink to fail")
	}
	if !strings.Contains(err.Error(), "symlink leak.yml points outside the pack directory ("+secret+")") {
		t.Errorf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "--follow-external-symlinks") {
		t.Errorf("error = %v", err)
	}

	out := filepath.Join(t.TempDir(), "out.yml")
	if err := runPackWithFollow(t, dir, out, true); err != nil {
		t.Fatalf("pack with --follow-external-symlinks: %v", err)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "secret: outside-tree") || !strings.Contains(text, "ok: true") {
		t.Fatalf("output:\n%s", text)
	}

	err = runPackWithFollow(t, goneDir, filepath.Join(t.TempDir(), "gone-out.yml"), false)
	if err == nil {
		t.Fatal("expected dangling symlink to fail")
	}
	want := "symlink gone.yml is broken: target " + missing + " does not exist"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want substring %s", err, want)
	}
}

// runPackWithFollow invokes the root command with the pack globals set, then restores them.
func runPackWithFollow(t *testing.T, packDir, outputPath string, follow bool) error {
	t.Helper()
	origDir, origOutput := dir, output
	origFormat, origMode := format, mode
	origMerge, origIndent := mergeStrategy, indent
	origQuote, origCheck := quote, check
	origIncludes, origEnableIncludes, origBooleans := includes, enableIncludes, convertBooleans
	origNormalize := normalizeValues
	origAnchors, origChroot := enableAnchors, chroot
	origCompact, origFollow := compactSequences, followExternalSymlinks
	origIndentLists := indentLists
	t.Cleanup(func() {
		dir, output = origDir, origOutput
		format, mode = origFormat, origMode
		mergeStrategy, indent = origMerge, origIndent
		quote, check = origQuote, origCheck
		includes, enableIncludes, convertBooleans = origIncludes, origEnableIncludes, origBooleans
		normalizeValues = origNormalize
		enableAnchors, chroot = origAnchors, origChroot
		compactSequences, followExternalSymlinks = origCompact, origFollow
		indentLists = origIndentLists
	})

	dir = packDir
	output = outputPath
	format = "yaml"
	mode = "canonical"
	mergeStrategy = "shallow"
	indent = 2
	quote = "single"
	check = false
	includes = true
	enableIncludes = true
	convertBooleans = false
	normalizeValues = false
	enableAnchors = false
	chroot = ""
	compactSequences = true
	indentLists = false
	followExternalSymlinks = follow
	clearIncludesFlagChanged()
	return rootCmd.RunE(rootCmd, nil)
}
