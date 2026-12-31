package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestCLI_VersionRejectsPackFlags(t *testing.T) {
	restorePackFlags(t)
	_, _, err := execRoot(t, []string{"version", "--mode", "bogus"})
	if err == nil {
		t.Fatal("fyaml version --mode bogus should fail")
	}
	if !strings.Contains(err.Error(), "unknown flag") && !strings.Contains(err.Error(), "mode") {
		t.Errorf("error = %v, want unknown pack flag", err)
	}
}

func TestCLI_DirRejectsExtraArgs(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, _, err := execRoot(t, []string{"--dir", dir, "extra"})
	if err == nil {
		t.Fatal("--dir with an extra positional argument should fail")
	}
	if !strings.Contains(err.Error(), "extra") && !strings.Contains(err.Error(), "--dir") {
		t.Errorf("error = %v, want extra argument rejected", err)
	}
}

func TestCLI_OutputDashWritesStdout(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	stdout, stderr, err := execRoot(t, []string{packDir, "-o", "-"})
	if err != nil {
		t.Fatalf("-o - should write to stdout: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "a: 1") {
		t.Errorf("stdout = %q, want packed YAML", stdout)
	}
	if _, statErr := os.Stat("-"); statErr == nil {
		_ = os.Remove("-")
		t.Fatal("-o - wrote a file named '-'")
	}
}

func TestCLI_FormatHelpDefaultOnce(t *testing.T) {
	flag := rootCmd.Flags().Lookup("format")
	if flag == nil {
		t.Fatal("format flag is missing")
	}
	if strings.Contains(flag.Usage, "default") {
		t.Errorf("format help %q repeats the default", flag.Usage)
	}
	if flag.DefValue != "yaml" {
		t.Errorf("format default = %q, want yaml", flag.DefValue)
	}
}

func TestCLI_EmptyQuoteRejected(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, _, err := execRoot(t, []string{packDir, "--quote="})
	if err == nil {
		t.Fatal("--quote= should be rejected")
	}
	if !errors.Is(err, fyaml.ErrInvalidQuote) {
		t.Errorf("error = %v, want ErrInvalidQuote", err)
	}
	if !strings.Contains(err.Error(), `invalid quote: ""`) {
		t.Errorf("error should quote the empty value, got %v", err)
	}
	for _, want := range []string{"single", "double", "legacy"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should list valid quote values, got %v", err)
			break
		}
	}
}

func TestCLI_UnknownQuoteRejected(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, _, err := execRoot(t, []string{packDir, "--quote", "bogus"})
	if err == nil {
		t.Fatal("--quote bogus should be rejected")
	}
	if !errors.Is(err, fyaml.ErrInvalidQuote) {
		t.Errorf("error = %v, want ErrInvalidQuote", err)
	}
	if !strings.Contains(err.Error(), `"bogus"`) {
		t.Errorf("error should quote the invalid value, got %v", err)
	}
}

func TestCLI_YAMLIndentRange(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	for _, indent := range []string{"1", "10"} {
		_, _, err := execRoot(t, []string{packDir, "--indent", indent})
		if err == nil {
			t.Errorf("YAML --indent %s should fail", indent)
			continue
		}
		if !strings.Contains(err.Error(), "2-9") {
			t.Errorf("YAML --indent %s error = %v, want 2-9", indent, err)
		}
	}
	_, stderr, err := execRoot(t, []string{packDir, "--format", "json", "--indent", "1"})
	if err != nil {
		t.Fatalf("JSON --indent 1 should succeed: %v\n%s", err, stderr)
	}
}

func TestCLI_BoolNegation(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{
		"m.yml": "x: !include nope.yml\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{packDir, "--mode", "preserve", "--no-includes"})
	if err != nil {
		t.Fatalf("--no-includes: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "!include nope.yml") {
		t.Errorf("--no-includes should leave the include unresolved:\n%s", stdout)
	}

	_, _, err = execRoot(t, []string{packDir, "--includes", "--no-includes"})
	if err == nil {
		t.Fatal("--includes with --no-includes should fail")
	}
	if !strings.Contains(err.Error(), "--includes") || !strings.Contains(err.Error(), "--no-includes") {
		t.Errorf("error = %v, want both flag names", err)
	}

	help := rootCmd.UsageTemplate()
	if !strings.Contains(help, "Any boolean flag can be negated with --no-.") {
		t.Errorf("usage template missing boolean negation note:\n%s", help)
	}
	noFlag := rootCmd.Flags().Lookup("no-includes")
	if noFlag == nil {
		t.Fatal("--no-includes should be registered")
	}
	if !noFlag.Hidden {
		t.Error("--no-includes should be hidden")
	}
}

func TestCLI_BareBoolHint(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, _, err := execRoot(t, []string{"--dir", packDir, "--includes", "false"})
	if err == nil {
		t.Fatal("--includes false should fail with a hint")
	}
	if !strings.Contains(err.Error(), "--includes=false") || !strings.Contains(err.Error(), "--no-includes") {
		t.Errorf("error = %v, want hint for --includes=false or --no-includes", err)
	}
}

func TestCLI_RuntimeErrorOmitsUsage(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{
		"a.yml": "a: *missing\n",
	}, nil)
	_, stderr, err := execRoot(t, []string{packDir})
	if err == nil {
		t.Fatal("unknown anchor should fail")
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("runtime error printed usage:\n%s", stderr)
	}
}

func TestCLI_UsageErrorPrintsUsage(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, stderr, err := execRoot(t, []string{packDir, "--quote", "bogus"})
	if err == nil {
		t.Fatal("invalid quote should fail")
	}
	if !strings.Contains(stderr, "Usage:") {
		t.Errorf("usage error should print usage:\n%s", stderr)
	}
}

func TestCLI_PackSubcommandHasFlags(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	stdout, stderr, err := execRoot(t, []string{"pack", packDir, "--mode", "preserve"})
	if err != nil {
		t.Fatalf("pack --mode preserve: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "a: 1") {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestCLI_OutputDashDoesNotCreateFile(t *testing.T) {
	restorePackFlags(t)
	work := t.TempDir()
	packDir := filepath.Join(work, "src")
	if err := os.Mkdir(packDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "a.yml"), []byte("a: 1\n"), 0o600); err != nil {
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

	stdout, stderr, err := execRoot(t, []string{packDir, "-o", "-"})
	if err != nil {
		t.Fatalf("-o - : %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "a: 1") {
		t.Errorf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(work, "-")); err == nil {
		t.Fatal("created a file named '-'")
	}
}
