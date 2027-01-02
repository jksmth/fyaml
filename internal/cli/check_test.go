package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestHandleCheck_Mismatch(t *testing.T) {
	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	opts := fyaml.PackOptions{Dir: packDir}

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "output.yml")
	if err := os.WriteFile(outputFile, []byte("test: different\n"), 0644); err != nil {
		t.Fatalf("Failed to create file: %v", err)
	}

	err := handleCheck(outputFile, opts)
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("handleCheck() error = %v, want ErrCheckMismatch", err)
	}
	var mm *fyaml.CheckMismatchError
	if !errors.As(err, &mm) {
		t.Fatalf("handleCheck() error type = %T, want *CheckMismatchError", err)
	}
	if !strings.Contains(mm.Diff, "-test: different\n") || !strings.Contains(mm.Diff, "+test: value\n") {
		t.Errorf("Diff missing changed lines:\n%s", mm.Diff)
	}
}

func TestCLI_CheckMatchAndMismatch(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	packed, stderr, err := execRoot(t, []string{packDir})
	if err != nil {
		t.Fatalf("pack: %v\n%s", err, stderr)
	}

	outFile := filepath.Join(t.TempDir(), "out.yml")
	if err := os.WriteFile(outFile, []byte(packed), 0644); err != nil {
		t.Fatal(err)
	}

	resetPackFlags(t)
	_, stderr, err = execRoot(t, []string{packDir, "-o", outFile, "--check"})
	if err != nil {
		t.Fatalf("--check match: %v\n%s", err, stderr)
	}
	if stderr != "" {
		t.Errorf("--check match stderr = %q, want empty", stderr)
	}

	if err := os.WriteFile(outFile, []byte("test: different\n"), 0644); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, stderr, err = execRoot(t, []string{packDir, "-o", outFile, "--check"})
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("--check mismatch error = %v, want ErrCheckMismatch", err)
	}
	if stderr != "fyaml check: output is not up to date\n" {
		t.Errorf("--check mismatch stderr = %q, want the existing first line only", stderr)
	}
}

func TestCLI_CheckDiffFlags(t *testing.T) {
	restorePackFlags(t)
	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	outFile := filepath.Join(t.TempDir(), "out.yml")
	if err := os.WriteFile(outFile, []byte("test: different\n"), 0644); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{packDir, "-o", outFile, "--check", "--diff"},
		{packDir, "-o", outFile, "--check", "--diff=true"},
	} {
		resetPackFlags(t)
		_, stderr, err := execRoot(t, args)
		if !errors.Is(err, fyaml.ErrCheckMismatch) {
			t.Fatalf("%v error = %v, want ErrCheckMismatch", args, err)
		}
		if !strings.HasPrefix(stderr, "fyaml check: output is not up to date\n") {
			t.Errorf("%v stderr missing first line:\n%s", args, stderr)
		}
		if !strings.Contains(stderr, "--- expected\n") || !strings.Contains(stderr, "+++ packed\n") {
			t.Errorf("%v stderr missing unified diff:\n%s", args, stderr)
		}
		if !strings.Contains(stderr, "-test: different\n") || !strings.Contains(stderr, "+test: value\n") {
			t.Errorf("%v stderr missing changed lines:\n%s", args, stderr)
		}
	}

	for _, args := range [][]string{
		{packDir, "-o", outFile, "--check", "--diff=false"},
		{packDir, "-o", outFile, "--check", "--no-diff"},
		{packDir, "-o", outFile, "--check"},
	} {
		resetPackFlags(t)
		_, stderr, err := execRoot(t, args)
		if !errors.Is(err, fyaml.ErrCheckMismatch) {
			t.Fatalf("%v error = %v, want ErrCheckMismatch", args, err)
		}
		if stderr != "fyaml check: output is not up to date\n" {
			t.Errorf("%v stderr = %q, want no diff", args, stderr)
		}
	}
}

func TestCLI_CheckDiffHelpAndNegation(t *testing.T) {
	restorePackFlags(t)
	stdout, _, err := execRoot(t, []string{"--help"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "--diff") || !strings.Contains(stdout, "Print a unified diff on --check mismatch") {
		t.Fatalf("help missing --diff:\n%s", stdout)
	}
	if flag := rootCmd.Flags().Lookup("no-diff"); flag == nil {
		t.Fatal("--no-diff negation was not registered")
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{"--diff", "--no-diff"})
	if err == nil || !strings.Contains(err.Error(), "--diff and --no-diff cannot be used together") {
		t.Fatalf("--diff with --no-diff error = %v", err)
	}
}

func TestCLI_CheckDiffEnvAndConfig(t *testing.T) {
	restorePackFlags(t)
	work := t.TempDir()
	packDir := filepath.Join(work, "pack")
	if err := os.Mkdir(packDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "test.yml"), []byte("test: value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(work, "out.yml")
	if err := os.WriteFile(outFile, []byte("test: different\n"), 0o600); err != nil {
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

	t.Setenv("FYAML_DIFF", "true")
	resetPackFlags(t)
	_, stderr, err := execRoot(t, []string{packDir, "-o", outFile, "--check"})
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("env mismatch error = %v", err)
	}
	if !strings.Contains(stderr, "--- expected\n") {
		t.Fatalf("FYAML_DIFF=true should print a diff:\n%s", stderr)
	}

	t.Setenv("FYAML_DIFF", "nope")
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{packDir, "-o", outFile, "--check"})
	if err == nil || !strings.Contains(err.Error(), "FYAML_DIFF") {
		t.Fatalf("invalid FYAML_DIFF error = %v", err)
	}

	t.Setenv("FYAML_DIFF", "")
	if err := os.WriteFile(filepath.Join(work, ".fyaml.yml"), []byte("diff: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resetPackFlags(t)
	_, stderr, err = execRoot(t, []string{packDir, "-o", outFile, "--check"})
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("config mismatch error = %v", err)
	}
	if !strings.Contains(stderr, "--- expected\n") {
		t.Fatalf("config diff: true should print a diff:\n%s", stderr)
	}

	resetPackFlags(t)
	_, stderr, err = execRoot(t, []string{packDir, "-o", outFile, "--check", "--no-diff"})
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("flag override error = %v", err)
	}
	if stderr != "fyaml check: output is not up to date\n" {
		t.Fatalf("--no-diff should override config, stderr = %q", stderr)
	}
}

func TestCLI_CheckExitCodes(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fyaml")
	build := exec.Command("go", "build", "-o", bin, "github.com/jksmth/fyaml/v2/cmd/fyaml")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	packed, err := exec.Command(bin, packDir).Output()
	if err != nil {
		t.Fatalf("pack: %v", err)
	}

	outFile := filepath.Join(t.TempDir(), "out.yml")
	if err := os.WriteFile(outFile, packed, 0644); err != nil {
		t.Fatal(err)
	}

	match := exec.Command(bin, packDir, "-o", outFile, "--check")
	if err := match.Run(); err != nil {
		t.Fatalf("match exit = %v, want 0", err)
	}

	if err := os.WriteFile(outFile, []byte("test: different\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mismatch := exec.Command(bin, packDir, "-o", outFile, "--check")
	err = mismatch.Run()
	if exitCode(err) != 2 {
		t.Fatalf("mismatch exit = %d (%v), want 2", exitCode(err), err)
	}

	diffCmd := exec.Command(bin, packDir, "-o", outFile, "--check", "--diff")
	var stderr strings.Builder
	diffCmd.Stderr = &stderr
	err = diffCmd.Run()
	if exitCode(err) != 2 {
		t.Fatalf("--diff mismatch exit = %d (%v), want 2", exitCode(err), err)
	}
	if !strings.Contains(stderr.String(), "--- expected\n") {
		t.Fatalf("--diff mismatch stderr missing diff:\n%s", stderr.String())
	}

	noDiff := exec.Command(bin, packDir, "-o", outFile, "--check", "--no-diff")
	stderr.Reset()
	noDiff.Stderr = &stderr
	err = noDiff.Run()
	if exitCode(err) != 2 {
		t.Fatalf("--no-diff mismatch exit = %d (%v), want 2", exitCode(err), err)
	}
	if stderr.String() != "fyaml check: output is not up to date\n" {
		t.Fatalf("--no-diff stderr = %q, want no diff", stderr.String())
	}

	bad := exec.Command(bin, filepath.Join(packDir, "missing"), "-o", outFile, "--check")
	err = bad.Run()
	if exitCode(err) != 1 {
		t.Fatalf("pack error exit = %d (%v), want 1", exitCode(err), err)
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}
