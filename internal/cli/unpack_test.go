package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetUnpackFlags(t *testing.T) {
	t.Helper()
	origSplits := unpackSplits
	origDryRun := unpackDryRun
	origForce := unpackForce
	origNoOrder := unpackNoOrderPrefix
	origVerbose := verbose
	origIndent := indent
	origCompact := compactSequences
	origQuote := quote
	t.Cleanup(func() {
		unpackSplits = origSplits
		unpackDryRun = origDryRun
		unpackForce = origForce
		unpackNoOrderPrefix = origNoOrder
		verbose = origVerbose
		indent = origIndent
		compactSequences = origCompact
		quote = origQuote
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})
	unpackSplits = nil
	unpackDryRun = false
	unpackForce = false
	unpackNoOrderPrefix = false
	verbose = false
	indent = 2
	compactSequences = false
	quote = ""
}

func TestUnpackCmd_DryRunAndWrite(t *testing.T) {
	resetUnpackFlags(t)

	tmp := t.TempDir()
	inFile := filepath.Join(tmp, "ci.yml")
	if err := os.WriteFile(inFile, []byte("name: CI\njobs:\n  build:\n    runs-on: ubuntu-latest\n  test:\n    runs-on: ubuntu-latest\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "wf")
	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"unpack", inFile, outDir, "--split", "jobs", "--dry-run"})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("unpack --dry-run failed: %v\nstderr=%s", err, stderr.String())
	}

	output := stdout.String()
	if !strings.Contains(output, "@.yml") || !strings.Contains(output, "jobs/") || !strings.Contains(output, "build.yml") || !strings.Contains(output, "Self-check: passed") {
		t.Fatalf("unexpected dry-run output:\n%s", output)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("expected --dry-run not to create %s", outDir)
	}

	// Now run without --dry-run.
	resetUnpackFlags(t)
	stdout.Reset()
	stderr.Reset()
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"unpack", inFile, outDir, "--split", "jobs"})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("unpack failed: %v\nstderr=%s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "jobs", "build.yml")); err != nil {
		t.Fatalf("expected jobs/build.yml to exist: %v", err)
	}
}

func TestUnpackCmd_ListSyntaxRejected(t *testing.T) {
	resetUnpackFlags(t)

	tmp := t.TempDir()
	inFile := filepath.Join(tmp, "rules.yml")
	if err := os.WriteFile(inFile, []byte("groups:\n  - name: api\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"unpack", inFile, filepath.Join(tmp, "out"), "--split", "groups[name]"})

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "list splitting needs v2") {
		t.Fatalf("expected v2 list error, got: %v", err)
	}
}
