package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2"
	"github.com/jksmth/fyaml/v2/internal/logger"
)

// Helper to create PackOptions for tests.
// Mode defaults to "canonical" if not specified (for mode-agnostic tests).
// Mode-specific tests (golden tests) should explicitly specify the mode.
func testOpts(dir, format string, enableIncludes, convertBooleans bool, mode ...string) fyaml.PackOptions {
	m := "canonical" // default for mode-agnostic tests
	if len(mode) > 0 && mode[0] != "" {
		m = mode[0]
	}
	return fyaml.PackOptions{
		Dir:         dir,
		Format:      fyaml.Format(format),
		Includes:    includesSetting(enableIncludes),
		YAMLVersion: yamlVersionSetting(convertBooleans),
		Indent:      2, // Default indent for tests
		Mode:        fyaml.Mode(m),
		Merge:       fyaml.MergeShallow, // Default merge strategy
	}
}

func yamlVersionSetting(convert bool) fyaml.YAMLVersion {
	if convert {
		return fyaml.YAMLVersion11
	}
	return ""
}

func includesSetting(enabled bool) fyaml.Includes {
	if enabled {
		return fyaml.IncludesOn
	}
	return fyaml.IncludesOff
}

// Helper to create PackOptions with merge strategy
func testOptsWithMerge(dir, format string, enableIncludes, convertBooleans bool, mergeStrategy string, mode ...string) fyaml.PackOptions {
	opts := testOpts(dir, format, enableIncludes, convertBooleans, mode...)
	if mergeStrategy == "deep" {
		opts.Merge = fyaml.MergeDeep
	} else {
		opts.Merge = fyaml.MergeShallow
	}
	return opts
}

// Helper to create PackOptions with custom indent
func testOptsWithIndent(dir, format string, enableIncludes, convertBooleans bool, indent int) fyaml.PackOptions {
	return fyaml.PackOptions{
		Dir:         dir,
		Format:      fyaml.Format(format),
		Includes:    includesSetting(enableIncludes),
		YAMLVersion: yamlVersionSetting(convertBooleans),
		Indent:      indent,
		Mode:        fyaml.ModeCanonical,
		Merge:       fyaml.MergeShallow,
	}
}

// assertErrorContains asserts that an error exists and contains the specified substring.
// If the error is nil or doesn't contain the substring, the test fails.
func assertErrorContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Errorf("error = %v, want error containing %q", err, substr)
	}
}

// assertNoError asserts that an error is nil. If the error is not nil, the test fails.
func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// createTestDir creates a temporary directory with the specified files and empty directories.
// The files map keys are relative paths (e.g., "dir/file.yml"), and values are file contents.
// The emptyDirs slice contains relative paths to empty directories to create.
// Returns the path to the created temporary directory.
func createTestDir(t *testing.T, files map[string]string, emptyDirs []string) string {
	t.Helper()
	tmpDir := t.TempDir()
	for path, content := range files {
		fullPath := filepath.Join(tmpDir, path)
		dir := filepath.Dir(fullPath)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatalf("Failed to create directory %q: %v", dir, err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0600); err != nil {
			t.Fatalf("Failed to create file %q: %v", fullPath, err)
		}
	}
	for _, dir := range emptyDirs {
		fullPath := filepath.Join(tmpDir, dir)
		if err := os.MkdirAll(fullPath, 0700); err != nil {
			t.Fatalf("Failed to create empty directory %q: %v", fullPath, err)
		}
	}
	return tmpDir
}

// assertOutputEqual asserts that two byte slices are equal.
// Provides a clear error message showing both got and want values.
func assertOutputEqual(t *testing.T, got, want []byte) {
	t.Helper()
	if string(got) != string(want) {
		t.Errorf("output does not match expected\nGot:\n%s\nWant:\n%s", string(got), string(want))
	}
}

func TestPack_InvalidYAML(t *testing.T) {
	// Test error handling for invalid YAML
	// Other successful cases are covered by TestPack_Golden_Canonical
	_, err := fyaml.Pack(context.Background(), testOpts("../../testdata/invalid-yaml", "yaml", false, false))
	assertErrorContains(t, err, "yaml")

	// Verify error includes file path for better debugging
	// Error may be "failed to parse YAML/JSON in" or "YAML/JSON syntax error in" depending on error type
	errStr := err.Error()
	hasPathContext := strings.Contains(errStr, "failed to parse YAML/JSON in") ||
		strings.Contains(errStr, "YAML/JSON syntax error in") ||
		strings.Contains(errStr, "YAML/JSON type errors in")
	if !hasPathContext {
		t.Errorf("error should include file path context: %v", err)
	}
}

func TestPack_ScalarFile(t *testing.T) {
	// Test that files containing only a scalar (not a map) return an error
	tests := []struct {
		name    string
		content string
	}{
		{"string", "hello"},
		{"number", "42"},
		{"boolean", "true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{
				"value.yml": tt.content,
			}, nil)

			_, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false))
			assertErrorContains(t, err, "expected map")
		})
	}
}

func TestPack_ArrayFile(t *testing.T) {
	// Test that files containing only an array (not a map) return an error using fixture
	_, err := fyaml.Pack(context.Background(), testOpts("../../testdata/array-file/input", "yaml", false, false))
	assertErrorContains(t, err, "expected map")
}

func TestPack_Golden_Canonical(t *testing.T) {
	tests := []struct {
		name     string
		dir      string
		expected string
	}{
		{
			name:     "simple",
			dir:      "../../testdata/simple/input",
			expected: "../../testdata/simple/expected-canonical.yml",
		},
		{
			name:     "nested",
			dir:      "../../testdata/nested/input",
			expected: "../../testdata/nested/expected-canonical.yml",
		},
		{
			name:     "at-root",
			dir:      "../../testdata/at-root/input",
			expected: "../../testdata/at-root/expected-canonical.yml",
		},
		{
			name:     "at-files",
			dir:      "../../testdata/at-files/input",
			expected: "../../testdata/at-files/expected-canonical.yml",
		},
		{
			name:     "ordering",
			dir:      "../../testdata/ordering/input",
			expected: "../../testdata/ordering/expected-canonical.yml",
		},
		{
			name:     "anchors",
			dir:      "../../testdata/anchors/input",
			expected: "../../testdata/anchors/expected-canonical.yml",
		},
		{
			name:     "includes",
			dir:      "../../testdata/includes/input",
			expected: "../../testdata/includes/expected-canonical.yml",
		},
		{
			name:     "at-directories",
			dir:      "../../testdata/at-directories/input",
			expected: "../../testdata/at-directories/expected-canonical.yml",
		},
		{
			name:     "cross-file-anchors",
			dir:      "../../testdata/cross-file-anchors/input",
			expected: "../../testdata/cross-file-anchors/expected-canonical.yml",
		},
		{
			name:     "composed-anchors",
			dir:      "../../testdata/composed-anchors/input",
			expected: "../../testdata/composed-anchors/expected-canonical.yml",
		},
		{
			name:     "binary",
			dir:      "../../testdata/binary/input",
			expected: "../../testdata/binary/expected-canonical.yml",
		},
		{
			name:     "values",
			dir:      "../../testdata/values/input",
			expected: "../../testdata/values/expected-canonical.yml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Includes are on by default. Cross-file anchors still need --anchors global.
			enableAnchors := tt.name == "cross-file-anchors" || tt.name == "composed-anchors"
			opts := testOpts(tt.dir, "yaml", true, false, "canonical")
			if enableAnchors {
				opts.Anchors = fyaml.AnchorsGlobal
			}
			// Default style is compact sequences and single quotes.
			result, err := fyaml.Pack(context.Background(), opts)
			assertNoError(t, err)

			expected, err := os.ReadFile(tt.expected)
			if err != nil {
				t.Fatalf("Failed to read expected file: %v", err)
			}

			assertOutputEqual(t, result, expected)
		})
	}
}

func TestPack_Golden_Preserve(t *testing.T) {
	tests := []struct {
		name     string
		dir      string
		expected string
	}{
		{
			name:     "simple",
			dir:      "../../testdata/simple/input",
			expected: "../../testdata/simple/expected-preserve.yml",
		},
		{
			name:     "nested",
			dir:      "../../testdata/nested/input",
			expected: "../../testdata/nested/expected-preserve.yml",
		},
		{
			name:     "at-root",
			dir:      "../../testdata/at-root/input",
			expected: "../../testdata/at-root/expected-preserve.yml",
		},
		{
			name:     "at-files",
			dir:      "../../testdata/at-files/input",
			expected: "../../testdata/at-files/expected-preserve.yml",
		},
		{
			name:     "ordering",
			dir:      "../../testdata/ordering/input",
			expected: "../../testdata/ordering/expected-preserve.yml",
		},
		{
			name:     "anchors",
			dir:      "../../testdata/anchors/input",
			expected: "../../testdata/anchors/expected-preserve.yml",
		},
		{
			name:     "includes",
			dir:      "../../testdata/includes/input",
			expected: "../../testdata/includes/expected-preserve.yml",
		},
		{
			name:     "at-directories",
			dir:      "../../testdata/at-directories/input",
			expected: "../../testdata/at-directories/expected-preserve.yml",
		},
		{
			name:     "cross-file-anchors",
			dir:      "../../testdata/cross-file-anchors/input",
			expected: "../../testdata/cross-file-anchors/expected-preserve.yml",
		},
		{
			name:     "composed-anchors",
			dir:      "../../testdata/composed-anchors/input",
			expected: "../../testdata/composed-anchors/expected-preserve.yml",
		},
		{
			name:     "binary",
			dir:      "../../testdata/binary/input",
			expected: "../../testdata/binary/expected-preserve.yml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Includes are on by default. Cross-file anchors still need --anchors global.
			enableAnchors := tt.name == "cross-file-anchors" || tt.name == "composed-anchors"
			opts := testOpts(tt.dir, "yaml", true, false, "preserve")
			if enableAnchors {
				opts.Anchors = fyaml.AnchorsGlobal
			}
			// Default style is compact sequences and single quotes.
			result, err := fyaml.Pack(context.Background(), opts)
			assertNoError(t, err)

			expected, err := os.ReadFile(tt.expected)
			if err != nil {
				t.Fatalf("Failed to read expected file: %v", err)
			}

			assertOutputEqual(t, result, expected)
		})
	}
}

func TestPack_NonexistentDir(t *testing.T) {
	_, err := fyaml.Pack(context.Background(), testOpts("nonexistent/dir", "yaml", false, false))
	// Error message may vary, but should contain something about the directory
	// Common error messages: "no such file", "not a directory", etc.
	if err == nil {
		t.Fatal("pack() expected error for nonexistent directory")
	}
	// Just verify an error was returned (error message format may vary by OS)
	if err.Error() == "" {
		t.Error("pack() error should have a message")
	}
}

func TestPack_EmptyDir(t *testing.T) {
	// Create a temporary empty directory (no files, no subdirectories)
	tmpDir := t.TempDir()

	// Test YAML format - should return empty bytes (aligns with yq)
	t.Run("yaml", func(t *testing.T) {
		result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false))
		if err != nil {
			t.Fatalf("pack() error = %v, expected no error for empty directory", err)
		}
		// Should produce empty bytes for completely empty directory
		if len(result) != 0 {
			t.Errorf("pack() result = %q, want empty bytes", string(result))
		}
	})

	// Test JSON format - should return "null\n" (aligns with jq/yq)
	t.Run("json", func(t *testing.T) {
		result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "json", false, false))
		if err != nil {
			t.Fatalf("pack() error = %v, expected no error for empty directory", err)
		}
		// Should produce "null\n" for completely empty directory
		if string(result) != "null\n" {
			t.Errorf("pack() result = %q, want 'null\\n'", string(result))
		}
	})
}

func TestPack_EmptySubdirs(t *testing.T) {
	// Test that directories with only empty subdirectories (no YAML files) are ignored
	// Empty directories don't appear in output - only directories with YAML content
	tmpDir := createTestDir(t, nil, []string{"services", "database"})

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false, "canonical"))
	if err != nil {
		t.Fatalf("pack() error = %v, expected no error for directories with empty subdirs", err)
	}

	// Empty directories should not appear in output
	resultStr := string(result)
	if strings.Contains(resultStr, "services") || strings.Contains(resultStr, "database") {
		t.Errorf("pack() result should not contain empty directory keys. Got: %s", resultStr)
	}
	// Result should be empty since there are no YAML files
	if len(result) != 0 {
		t.Errorf("pack() should return empty result for directories with no YAML files. Got: %s", resultStr)
	}
}

func TestPack_JSONInput_Golden(t *testing.T) {
	// Test that JSON files are processed correctly using fixtures
	result, err := fyaml.Pack(context.Background(), testOpts("../../testdata/json-input/input", "yaml", false, false))
	assertNoError(t, err)

	expected, err := os.ReadFile("../../testdata/json-input/expected-canonical.yml")
	if err != nil {
		t.Fatalf("Failed to read expected file: %v", err)
	}

	assertOutputEqual(t, result, expected)
}

func TestPack_JSONOutput(t *testing.T) {
	// Test JSON output format with content
	// Note: Empty directory JSON output is tested in TestPack_EmptyDir
	result, err := fyaml.Pack(context.Background(), testOpts("../../testdata/simple/input", "json", false, false))
	assertNoError(t, err)

	resultStr := string(result)
	if len(resultStr) == 0 {
		t.Error("pack() returned empty JSON output")
	}
	// Should start with { or [ for valid JSON
	if resultStr[0] != '{' && resultStr[0] != '[' {
		t.Errorf("pack() JSON output doesn't start with { or [. Got: %s", resultStr[:min(50, len(resultStr))])
	}
}

func TestPack_InvalidFormat(t *testing.T) {
	// Test invalid format parameter
	_, err := fyaml.Pack(context.Background(), testOpts("../../testdata/simple/input", "invalid", false, false))
	if err == nil {
		t.Error("Pack() should return error for invalid format")
	}
	if !errors.Is(err, fyaml.ErrInvalidFormat) {
		t.Errorf("error should be ErrInvalidFormat, got: %v", err)
	}
}

func TestWriteOutput_Stdout(t *testing.T) {
	// Test stdout path
	result := []byte("test output\n")
	err := writeOutput("", result)
	if err != nil {
		t.Errorf("writeOutput() to stdout error = %v", err)
	}
}

func TestWriteOutput_File(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "output.yml")
	result := []byte("test: value\n")

	err := writeOutput(outputFile, result)
	if err != nil {
		t.Fatalf("writeOutput() error = %v", err)
	}

	// Verify file exists and has correct content
	content, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}
	assertOutputEqual(t, content, result)

	// Windows reports 0666 for a writable file; Unix modes are not preserved.
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(outputFile)
	if err != nil {
		t.Fatalf("Failed to stat output file: %v", err)
	}
	expectedPerms := os.FileMode(0644)
	if info.Mode().Perm() != expectedPerms {
		t.Errorf("writeOutput() permissions = %o, want %o", info.Mode().Perm(), expectedPerms)
	}
}

func TestWriteOutput_AtomicWrite(t *testing.T) {
	// Test that atomic write replaces existing file correctly
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "output.yml")
	originalContent := []byte("original content\n")

	// Create existing file
	if err := os.WriteFile(outputFile, originalContent, 0644); err != nil {
		t.Fatalf("Failed to create existing file: %v", err)
	}

	// Write new content atomically
	newContent := []byte("new content\n")
	err := writeOutput(outputFile, newContent)
	if err != nil {
		t.Fatalf("writeOutput() error = %v", err)
	}

	// Verify new content replaced old content
	content, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}
	assertOutputEqual(t, content, newContent)
}

func TestWriteOutput_CreateTempError(t *testing.T) {
	// Test with invalid directory (should fail to create temp file)
	invalidDir := "/nonexistent/path/that/does/not/exist"
	outputFile := filepath.Join(invalidDir, "output.yml")

	err := writeOutput(outputFile, []byte("test"))
	assertErrorContains(t, err, "failed to create temp file")
}

func TestHandleCheck_Success(t *testing.T) {
	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	opts := fyaml.PackOptions{Dir: packDir}
	content, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "output.yml")

	// Create existing file with matching content
	if err := os.WriteFile(outputFile, content, 0644); err != nil {
		t.Fatalf("Failed to create file: %v", err)
	}

	err = handleCheck(outputFile, opts)
	if err != nil {
		t.Errorf("handleCheck() error = %v, want nil", err)
	}
}

// Note: Tests for handleCheck mismatch and nonexistent file scenarios are not included
// because handleCheck calls os.Exit(2) on mismatch, which terminates the test process.
// This behavior is tested via integration tests in the CI pipeline (verify-testdata step).

func TestHandleCheck_StdinTerminal(t *testing.T) {
	// Test error when stdin is a terminal without input
	// We can't easily simulate a terminal in tests, but we can test the logic
	// by checking that the function properly handles the terminal case
	// In practice, this will be a terminal, so we'll test the error message path
	// by using the actual stdin (which may be a terminal in test environment)
	// However, we can't reliably test this without mocking, so we'll skip
	// the terminal detection test and rely on integration testing
	// Instead, we test that pipe-based stdin works correctly
}

func TestHandleCheck_EmptyOutput_WithPipe(t *testing.T) {
	// Test that empty output with pipe stdin works (reads from stdin)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	defer func() { _ = r.Close() }()

	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	// Write empty content to pipe and close
	_ = w.Close()

	// Test with empty output - should read from stdin (empty) and compare
	// YAML format: empty stdin should match empty result
	err = handleCheck("", fyaml.PackOptions{Dir: t.TempDir()})
	if err != nil {
		t.Errorf("handleCheck() with empty stdin and empty result should succeed, got error: %v", err)
	}
}

func TestHandleCheck_StdinSuccess(t *testing.T) {
	// Test successful comparison with stdin input
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	defer func() { _ = r.Close() }()

	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	opts := fyaml.PackOptions{Dir: packDir}
	expected, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	// Write content to pipe in goroutine
	go func() {
		defer func() { _ = w.Close() }()
		_, _ = w.Write(expected)
	}()

	// Test with empty output (implicit stdin)
	err = handleCheck("", opts)
	if err != nil {
		t.Errorf("handleCheck() with matching stdin should succeed, got error: %v", err)
	}
}

func TestHandleCheck_StdinSuccess_ExplicitDash(t *testing.T) {
	// Test successful comparison with explicit --output -
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	defer func() { _ = r.Close() }()

	oldStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	packDir := createTestDir(t, map[string]string{
		"test.yml": "test: value\n",
	}, nil)
	opts := fyaml.PackOptions{Dir: packDir}
	expected, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	// Write content to pipe in goroutine
	go func() {
		defer func() { _ = w.Close() }()
		_, _ = w.Write(expected)
	}()

	// Test with explicit dash
	err = handleCheck("-", opts)
	if err != nil {
		t.Errorf("handleCheck() with matching stdin and explicit dash should succeed, got error: %v", err)
	}
}

func TestHandleCheck_StdinEmpty(t *testing.T) {
	// Test comparison with empty stdin (should compare against empty for YAML, null\n for JSON)
	t.Run("yaml", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("Failed to create pipe: %v", err)
		}
		defer func() { _ = r.Close() }()

		oldStdin := os.Stdin
		os.Stdin = r
		defer func() { os.Stdin = oldStdin }()

		// Close write end immediately (empty stdin)
		_ = w.Close()

		// Compare against empty result - should match (YAML format)
		err = handleCheck("", fyaml.PackOptions{Dir: t.TempDir()})
		if err != nil {
			t.Errorf("handleCheck() with empty stdin and empty result should succeed, got error: %v", err)
		}
	})

	t.Run("json", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("Failed to create pipe: %v", err)
		}
		defer func() { _ = r.Close() }()

		oldStdin := os.Stdin
		os.Stdin = r
		defer func() { os.Stdin = oldStdin }()

		// Close write end immediately (empty stdin)
		_ = w.Close()

		// Compare against null\n result - should match (JSON format normalizes empty to null\n)
		err = handleCheck("", fyaml.PackOptions{Dir: t.TempDir(), Format: fyaml.FormatJSON})
		if err != nil {
			t.Errorf("handleCheck() with empty stdin and null\\n result should succeed for JSON, got error: %v", err)
		}
	})

	// Compare against non-empty result - should mismatch (but we can't test os.Exit)
	// The mismatch/exit behavior is tested via integration tests in CI
}

func TestHandleCheck_ReadFileError(t *testing.T) {
	// Test error path when ReadFile fails (not IsNotExist)
	// Use a directory path instead of file to trigger read error
	tmpDir := t.TempDir()

	err := handleCheck(tmpDir, fyaml.PackOptions{Dir: t.TempDir()})
	assertErrorContains(t, err, "failed to read output file")
}

func TestPack_EnableIncludes(t *testing.T) {
	// Test the --includes extension feature
	tmpDir := createTestDir(t, map[string]string{
		"commands/scripts/hello.sh": "#!/bin/bash\necho 'Hello World'",
		"commands/hello.yml": `description: A test command
steps:
  - run:
      name: Hello
      command: <<include(scripts/hello.sh)>>`,
	}, nil)

	// Default (Includes unset) resolves the directive.
	result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: tmpDir})
	assertNoError(t, err)
	resultStr := string(result)
	if strings.Contains(resultStr, "<<include") {
		t.Error("pack() with default options should replace include directive")
	}
	if !strings.Contains(resultStr, "echo 'Hello World'") {
		t.Errorf("pack() with default options should contain included content. Got:\n%s", resultStr)
	}

	// Explicitly disabled includes leave the directive in the document.
	result, err = fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false))
	assertNoError(t, err)
	resultStr = string(result)
	if !strings.Contains(resultStr, "<<include(scripts/hello.sh)>>") {
		t.Error("pack() with IncludesOff should preserve include directive")
	}
}

func TestPack_EnableIncludes_ErrorFileNotFound(t *testing.T) {
	// Test error handling when included file doesn't exist
	tmpDir := createTestDir(t, map[string]string{
		"commands/hello.yml": `command: <<include(nonexistent.sh)>>`,
	}, nil)

	_, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", true, false))
	assertErrorContains(t, err, "file not found")
}

func TestPack_EnableIncludes_RelativePathWithParent(t *testing.T) {
	// Test that relative paths with ../ work in include directives
	tmpDir := createTestDir(t, map[string]string{
		"scripts/script.sh": "echo 'relative path with ..'",
		"commands/test.yml": `command: <<include(../scripts/script.sh)>>`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", true, false, "canonical"))
	assertNoError(t, err)

	resultStr := string(result)
	if !strings.Contains(resultStr, "echo 'relative path with ..'") {
		t.Errorf("pack() should contain included content from relative path. Got:\n%s", resultStr)
	}
}

// callWithin fails the test if fn does not return before d, so a cycle
// regression fails instead of hanging.
func callWithin(t *testing.T, d time.Duration, fn func() error) error {
	t.Helper()
	errCh := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				errCh <- fmt.Errorf("panic: %v", r)
			}
		}()
		errCh <- fn()
	}()
	select {
	case err := <-errCh:
		return err
	case <-time.After(d):
		t.Fatalf("include processing timed out after %s", d)
		return nil
	}
}

func TestPack_IncludeCycles(t *testing.T) {
	// Pack must fail on an !include loop and still expand a file that is
	// included more than once when there is no loop.
	tests := []struct {
		name      string
		files     map[string]string
		packDir   string
		chroot    bool
		wantErr   string
		wantText  string
		wantCount int
	}{
		{
			name: "self",
			files: map[string]string{
				"self.yml": "a: !include self.yml\n",
			},
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "dot-self",
			files: map[string]string{
				"self.yml": "a: !include ./self.yml\n",
			},
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "parent-self",
			files: map[string]string{
				"self.yml": "a: !include sub/../self.yml\n",
			},
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "mutual",
			files: map[string]string{
				"a.yml": "a: !include b.yml\n",
				"b.yml": "b: !include a.yml\n",
			},
			wantErr: "include cycle detected: a.yml -> b.yml -> a.yml",
		},
		{
			name: "three-file",
			files: map[string]string{
				"a.yml":     "x: !include sub/b.yml\n",
				"sub/b.yml": "y: !include c.yml\n",
				"sub/c.yml": "z: !include ../a.yml\n",
			},
			wantErr: "include cycle detected: a.yml -> sub/b.yml -> sub/c.yml -> a.yml",
		},
		{
			name: "outside-pack-dir",
			files: map[string]string{
				"config/a.yml": "b: !include ../shared/b.yml\n",
				"shared/b.yml": "a: !include ../config/a.yml\n",
			},
			packDir: "config",
			chroot:  true,
			wantErr: "include cycle detected: a.yml -> ../shared/b.yml -> a.yml",
		},
		{
			name: "diamond",
			files: map[string]string{
				"a.yml": "b: !include b.yml\nc: !include c.yml\n",
				"b.yml": "d: !include d.yml\n",
				"c.yml": "d: !include d.yml\n",
				"d.yml": "value: shared\n",
			},
			wantText:  "value: shared",
			wantCount: 2,
		},
		{
			name: "repeated",
			files: map[string]string{
				"a.yml":      "one: !include shared.yml\ntwo: !include shared.yml\n",
				"shared.yml": "value: once\n",
			},
			wantText:  "value: once",
			wantCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := createTestDir(t, tt.files, nil)
			packDir := root
			if tt.packDir != "" {
				packDir = filepath.Join(root, tt.packDir)
			}
			opts := testOpts(packDir, "yaml", true, false)
			if tt.chroot {
				opts.Chroot = root
			}

			var result []byte
			err := callWithin(t, 2*time.Second, func() error {
				var packErr error
				result, packErr = fyaml.Pack(context.Background(), opts)
				return packErr
			})
			if tt.wantErr != "" {
				assertErrorContains(t, err, tt.wantErr)
				return
			}
			assertNoError(t, err)
			outStr := string(result)
			if strings.Contains(outStr, "!include") {
				t.Fatalf("includes were not expanded:\n%s", outStr)
			}
			if got := strings.Count(outStr, tt.wantText); got < tt.wantCount {
				t.Fatalf("output has %d occurrences of %q, want at least %d:\n%s", got, tt.wantText, tt.wantCount, outStr)
			}
		})
	}
}

func TestPack_IncludeCycle_AnchorsEnabled(t *testing.T) {
	// Anchor collection also expands includes. A cycle there must fail
	// rather than retry forever.
	tmpDir := createTestDir(t, map[string]string{
		"self.yml": "a: !include self.yml\n",
	}, nil)
	opts := testOpts(tmpDir, "yaml", true, false)
	opts.Anchors = fyaml.AnchorsGlobal

	err := callWithin(t, 2*time.Second, func() error {
		_, packErr := fyaml.Pack(context.Background(), opts)
		return packErr
	})
	assertErrorContains(t, err, "include cycle detected: self.yml -> self.yml")
}

func TestPack_EnableIncludes_InvalidYAMLWithIncludes(t *testing.T) {
	// Test that invalid YAML still fails even with includes enabled
	tmpDir := createTestDir(t, map[string]string{
		"invalid.yml": "key: [unclosed", // Invalid YAML that would fail Unmarshal
	}, nil)

	_, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", true, false))
	if err == nil {
		t.Error("pack() expected error for invalid YAML even with includes enabled")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestPack_EmptyDir_Warning(t *testing.T) {
	// Test that empty directory warning uses the logger
	tmpDir := t.TempDir()

	var buf bytes.Buffer
	log := logger.New(&buf, false) // Even without verbose, warnings should show

	opts := testOpts(tmpDir, "yaml", false, false)
	opts.Logger = log
	_, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("pack() error = %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "[WARN]") {
		t.Errorf("pack() empty dir should produce [WARN], got: %s", output)
	}
	if !strings.Contains(output, "no YAML/JSON files found") {
		t.Errorf("pack() warning should mention no files, got: %s", output)
	}
}

func TestPack_DefaultCompactSequences(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.yml")
	testYAML := `items:
  - name: first
    value: 1
  - name: second
    value: 2`
	if err := os.WriteFile(testFile, []byte(testYAML), 0644); err != nil {
		t.Fatal(err)
	}

	opts := testOpts(dir, "yaml", false, false, "canonical")
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)

	output := string(result)
	if !strings.Contains(output, "items:\n- name:") {
		t.Errorf("default output should use compact sequences, got:\n%s", output)
	}
	if strings.Contains(output, "items:\n  - name:") {
		t.Errorf("default output indented lists:\n%s", output)
	}
}

func TestPack_IndentLists(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.yml")
	testYAML := `items:
  - name: first
    value: 1
  - name: second
    value: 2`
	if err := os.WriteFile(testFile, []byte(testYAML), 0644); err != nil {
		t.Fatal(err)
	}

	opts := testOpts(dir, "yaml", false, false, "canonical")
	opts.IndentLists = fyaml.IndentListsOn
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)

	output := string(result)
	if !strings.Contains(output, "items:\n  - name:") {
		t.Errorf("IndentListsOn should indent sequences, got:\n%s", output)
	}
}

func TestPack_SingleQuote(t *testing.T) {
	opts := testOpts("../../testdata/simple/input", "yaml", false, false, "canonical")
	opts.Quote = fyaml.QuoteSingle
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)
	// Just verify it doesn't error - actual quoting behavior depends on whether strings need quoting
	if len(result) == 0 {
		t.Error("Expected non-empty output")
	}
}

func TestPack_DoubleQuote(t *testing.T) {
	opts := testOpts("../../testdata/simple/input", "yaml", false, false, "canonical")
	opts.Quote = fyaml.QuoteDouble
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)
	// Just verify it doesn't error - actual quoting behavior depends on whether strings need quoting
	if len(result) == 0 {
		t.Error("Expected non-empty output")
	}
}

func TestPack_ConvertBooleans(t *testing.T) {
	// Test the --convert-booleans flag using fixtures
	tests := []struct {
		name            string
		convertBooleans bool
		expectedFile    string
	}{
		{
			name:            "without conversion",
			convertBooleans: false,
			expectedFile:    "../../testdata/convert-booleans/expected-canonical-without-conversion.yml",
		},
		{
			name:            "with conversion",
			convertBooleans: true,
			expectedFile:    "../../testdata/convert-booleans/expected-canonical-with-conversion.yml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := testOpts("../../testdata/convert-booleans/input", "yaml", false, tt.convertBooleans)
			// Default style is compact sequences and single quotes.
			result, err := fyaml.Pack(context.Background(), opts)
			assertNoError(t, err)

			expected, err := os.ReadFile(tt.expectedFile)
			if err != nil {
				t.Fatalf("Failed to read expected file: %v", err)
			}

			assertOutputEqual(t, result, expected)
		})
	}
}

func TestPack_ConvertBooleans_WithIncludes(t *testing.T) {
	// Test that normalization works together with includes using fixtures
	result, err := fyaml.Pack(context.Background(), testOpts("../../testdata/convert-booleans-with-includes/input", "yaml", true, true))
	assertNoError(t, err)

	expected, err := os.ReadFile("../../testdata/convert-booleans-with-includes/expected-canonical.yml")
	if err != nil {
		t.Fatalf("Failed to read expected file: %v", err)
	}

	assertOutputEqual(t, result, expected)
}

func TestPack_ConvertBooleans_AllVariants(t *testing.T) {
	// Test all boolean variants (y, Y, yes, Yes, YES, on, On, ON, n, N, no, No, NO, off, Off, OFF)
	// Use unique keys for each variant to avoid duplicate key errors after conversion
	yamlContent := `true_values:
  val_y: y
  val_Y: Y
  val_yes: yes
  val_Yes: Yes
  val_YES: YES
  val_on: on
  val_On: On
  val_ON: ON
false_values:
  val_n: n
  val_N: N
  val_no: no
  val_No: No
  val_NO: NO
  val_off: off
  val_Off: Off
  val_OFF: OFF`
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": yamlContent,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, true))
	if err != nil {
		t.Fatalf("pack() error = %v", err)
	}
	resultStr := string(result)

	// All true variants should become true
	trueVariants := []string{"val_y: true", "val_Y: true", "val_yes: true", "val_Yes: true", "val_YES: true", "val_on: true", "val_On: true", "val_ON: true"}
	for _, variant := range trueVariants {
		if !strings.Contains(resultStr, variant) {
			t.Errorf("pack() should convert %q to true. Got:\n%s", variant, resultStr)
		}
	}

	// All false variants should become false
	falseVariants := []string{"val_n: false", "val_N: false", "val_no: false", "val_No: false", "val_NO: false", "val_off: false", "val_Off: false", "val_OFF: false"}
	for _, variant := range falseVariants {
		if !strings.Contains(resultStr, variant) {
			t.Errorf("pack() should convert %q to false. Got:\n%s", variant, resultStr)
		}
	}
}

func TestPack_ConvertBooleans_AlreadyBoolean(t *testing.T) {
	// Test that already-boolean values (true/false) are not double-converted
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `enabled: true
disabled: false`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, true))
	assertNoError(t, err)
	resultStr := string(result)

	// Already boolean values should remain as booleans
	if !strings.Contains(resultStr, "enabled: true") {
		t.Errorf("pack() should preserve already-boolean true. Got:\n%s", resultStr)
	}
	if !strings.Contains(resultStr, "disabled: false") {
		t.Errorf("pack() should preserve already-boolean false. Got:\n%s", resultStr)
	}
}

func TestPack_ConvertBooleans_DeeplyNested(t *testing.T) {
	// Test convert-booleans in deeply nested structures using fixtures
	result, err := fyaml.Pack(context.Background(), testOpts("../../testdata/convert-booleans-deeply-nested/input", "yaml", false, true))
	assertNoError(t, err)

	expected, err := os.ReadFile("../../testdata/convert-booleans-deeply-nested/expected-canonical.yml")
	if err != nil {
		t.Fatalf("Failed to read expected file: %v", err)
	}

	assertOutputEqual(t, result, expected)
}

func TestPack_WithLogger(t *testing.T) {
	// Test that pack() works correctly with different logger configurations
	tmpDir := createTestDir(t, map[string]string{
		"test.yml": "key: value",
	}, nil)

	tests := []struct {
		name           string
		verbose        bool
		validateOutput func(t *testing.T, result []byte, logOutput string)
	}{
		{
			name:    "nil logger",
			verbose: false, // Not used for nil case
			validateOutput: func(t *testing.T, result []byte, logOutput string) {
				if len(result) == 0 {
					t.Error("pack() should return result even with nil logger")
				}
			},
		},
		{
			name:    "verbose logger",
			verbose: true,
			validateOutput: func(t *testing.T, result []byte, logOutput string) {
				if len(result) == 0 {
					t.Error("pack() should return result")
				}
				if !strings.Contains(logOutput, "[DEBUG] Processing:") {
					t.Errorf("pack() should log processing messages, got: %s", logOutput)
				}
				if !strings.Contains(logOutput, "test.yml") {
					t.Errorf("pack() should log file paths, got: %s", logOutput)
				}
			},
		},
		{
			name:    "quiet logger",
			verbose: false,
			validateOutput: func(t *testing.T, result []byte, logOutput string) {
				if len(result) == 0 {
					t.Error("pack() should return result")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			var testLogger logger.Logger
			if tt.name == "nil logger" {
				testLogger = nil
			} else {
				testLogger = logger.New(&buf, tt.verbose)
			}

			opts := testOpts(tmpDir, "yaml", false, false)
			opts.Logger = testLogger
			result, err := fyaml.Pack(context.Background(), opts)
			if err != nil {
				t.Fatalf("pack() error = %v", err)
			}

			logOutput := buf.String()
			tt.validateOutput(t, result, logOutput)
		})
	}
}

func TestPack_Indent_YAML(t *testing.T) {
	// Test indent values for YAML (default and custom).
	// fyaml itself requires 2-9 for YAML.
	tests := []struct {
		name        string
		indent      int
		expectError bool
	}{
		{"default (2 spaces)", 2, false},
		{"1 space (rejected)", 1, true},
		{"4 spaces", 4, false},
		{"8 spaces", 8, false},
		{"10 spaces (rejected)", 10, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fyaml.Pack(context.Background(), testOptsWithIndent("../../testdata/simple/input", "yaml", false, false, tt.indent))
			if tt.expectError {
				if err == nil {
					t.Fatalf("pack() expected error for indent %d with YAML (must be 2-9)", tt.indent)
				}
				if !errors.Is(err, fyaml.ErrInvalidIndent) {
					t.Errorf("pack() error should be ErrInvalidIndent, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("pack() error = %v", err)
			}

			resultStr := string(result)
			indentStr := strings.Repeat(" ", tt.indent)
			expectedPrefix := indentStr + "item1:"

			if !strings.Contains(resultStr, expectedPrefix) {
				t.Errorf("pack() YAML output should use %d-space indent. Expected line starting with %q. Got:\n%s", tt.indent, expectedPrefix, resultStr)
			}
		})
	}
}

// longPlainScalar is 20 words and longer than 120 characters, so go-yaml v4's
// default 80-column width would fold it. It stays one plain scalar either way.
const longPlainScalar = "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty"

func TestPack_LongPlainScalarNotWrapped(t *testing.T) {
	restorePackFlags(t)

	words := strings.Fields(longPlainScalar)
	if len(words) < 20 || len(longPlainScalar) <= 120 {
		t.Fatalf("fixture must be at least 20 words and longer than 120 characters, got %d words and %d characters", len(words), len(longPlainScalar))
	}

	// A root file is merged at the document root, so nest the scalar. Its
	// indent then follows the default (2) and --indent 4.
	dir := createTestDir(t, map[string]string{
		"note.yml": "outer:\n  message: " + longPlainScalar + "\n",
	}, nil)

	t.Run("yaml", func(t *testing.T) {
		cases := []struct {
			name   string
			args   []string
			indent int
		}{
			{name: "default indent", indent: 2},
			{name: "--indent 4", args: []string{"--indent", "4"}, indent: 4},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stdout, stderr, err := execRoot(t, append([]string{dir}, tc.args...))
				if err != nil {
					t.Fatalf("pack: %v\nstderr: %s", err, stderr)
				}
				wantLine := strings.Repeat(" ", tc.indent) + "message: " + longPlainScalar
				if !strings.Contains(stdout, wantLine+"\n") || strings.Count(stdout, longPlainScalar) != 1 {
					t.Fatalf("long plain scalar was wrapped\nstdout:\n%s", stdout)
				}
			})
		}
	})

	// JSON uses encoding/json. YAML line width must not change it.
	t.Run("json", func(t *testing.T) {
		cases := []struct {
			name   string
			args   []string
			indent int
		}{
			{name: "default indent", args: []string{"--format", "json"}, indent: 2},
			{name: "--indent 4", args: []string{"--format", "json", "--indent", "4"}, indent: 4},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stdout, stderr, err := execRoot(t, append([]string{dir}, tc.args...))
				if err != nil {
					t.Fatalf("pack: %v\nstderr: %s", err, stderr)
				}
				wantLine := strings.Repeat(" ", tc.indent*2) + `"message": "` + longPlainScalar + `"`
				if !strings.Contains(stdout, wantLine) {
					t.Fatalf("JSON long scalar changed\nstdout:\n%s", stdout)
				}
				for _, line := range strings.Split(stdout, "\n") {
					if strings.Contains(line, `"message"`) && !strings.Contains(line, longPlainScalar) {
						t.Fatalf("JSON message line does not hold the full scalar: %q\nstdout:\n%s", line, stdout)
					}
				}
			})
		}
	})
}

func TestPack_LineWidth(t *testing.T) {
	restorePackFlags(t)

	flag := rootCmd.Flags().Lookup("line-width")
	if flag == nil {
		t.Fatal("line-width flag should exist")
	}
	if flag.DefValue != "0" {
		t.Fatalf("line-width default = %q, want 0", flag.DefValue)
	}
	for _, want := range []string{"0", "negative"} {
		if !strings.Contains(flag.Usage, want) {
			t.Errorf("line-width help %q missing %q", flag.Usage, want)
		}
	}

	dir := createTestDir(t, map[string]string{
		"note.yml": "outer:\n  message: " + longPlainScalar + "\n",
	}, nil)

	defaultOut, stderr, err := execRoot(t, []string{dir})
	if err != nil {
		t.Fatalf("default pack: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(defaultOut, "  message: "+longPlainScalar+"\n") {
		t.Fatalf("default output wrapped the scalar\n%s", defaultOut)
	}

	for _, width := range []string{"0", "-1"} {
		t.Run("cli "+width, func(t *testing.T) {
			stdout, stderr, err := execRoot(t, []string{dir, "--line-width", width})
			if err != nil {
				t.Fatalf("pack: %v\nstderr: %s", err, stderr)
			}
			if stdout != defaultOut {
				t.Fatalf("--line-width %s changed output\n%s", width, stdout)
			}
		})
	}

	t.Run("cli 40 wraps", func(t *testing.T) {
		stdout, stderr, err := execRoot(t, []string{dir, "--line-width", "40"})
		if err != nil {
			t.Fatalf("pack: %v\nstderr: %s", err, stderr)
		}
		assertPlainScalarWrapped(t, stdout, 40)
	})

	t.Run("pack subcommand wraps", func(t *testing.T) {
		stdout, stderr, err := execRoot(t, []string{"pack", dir, "--line-width", "40"})
		if err != nil {
			t.Fatalf("pack: %v\nstderr: %s", err, stderr)
		}
		assertPlainScalarWrapped(t, stdout, 40)
	})

	t.Run("json ignores flag", func(t *testing.T) {
		without, stderr, err := execRoot(t, []string{dir, "--format", "json"})
		if err != nil {
			t.Fatalf("pack: %v\nstderr: %s", err, stderr)
		}
		with, stderr, err := execRoot(t, []string{dir, "--format", "json", "--line-width", "40"})
		if err != nil {
			t.Fatalf("pack: %v\nstderr: %s", err, stderr)
		}
		if with != without {
			t.Fatalf("JSON changed with --line-width\nwithout:\n%s\nwith:\n%s", without, with)
		}
		wantLine := `    "message": "` + longPlainScalar + `"`
		if !strings.Contains(with, wantLine) {
			t.Fatalf("JSON message was wrapped\n%s", with)
		}
	})

	t.Run("api", func(t *testing.T) {
		packWidth := func(width int, format, mode string) string {
			t.Helper()
			opts := testOpts(dir, format, false, false, mode)
			opts.LineWidth = width
			got, err := fyaml.Pack(context.Background(), opts)
			if err != nil {
				t.Fatalf("Pack(lineWidth=%d, %s, %s): %v", width, format, mode, err)
			}
			return string(got)
		}

		if got := packWidth(0, "yaml", "canonical"); got != defaultOut {
			t.Fatalf("API LineWidth 0 differs from CLI default\n%s", got)
		}
		if got := packWidth(-5, "yaml", "canonical"); got != defaultOut {
			t.Fatalf("API LineWidth -5 wrapped the scalar\n%s", got)
		}
		assertPlainScalarWrapped(t, packWidth(40, "yaml", "canonical"), 40)
		assertPlainScalarWrapped(t, packWidth(40, "yaml", "preserve"), 40)

		jsonDefault := packWidth(0, "json", "canonical")
		jsonWide := packWidth(40, "json", "canonical")
		if jsonDefault != jsonWide {
			t.Fatalf("API JSON changed with LineWidth\ndefault:\n%s\nwide:\n%s", jsonDefault, jsonWide)
		}
		if !strings.Contains(jsonWide, `"message": "`+longPlainScalar+`"`) {
			t.Fatalf("API JSON message was wrapped\n%s", jsonWide)
		}
	})
}

func assertPlainScalarWrapped(t *testing.T, doc string, width int) {
	t.Helper()
	if strings.Contains(doc, longPlainScalar) {
		t.Fatalf("plain scalar was not wrapped at %d columns\n%s", width, doc)
	}
	var out struct {
		Outer struct {
			Message string `yaml:"message"`
		} `yaml:"outer"`
	}
	if err := yaml.Unmarshal([]byte(doc), &out); err != nil {
		t.Fatalf("unmarshal wrapped YAML: %v\n%s", err, doc)
	}
	if out.Outer.Message != longPlainScalar {
		t.Fatalf("wrapped scalar value = %q", out.Outer.Message)
	}
	// The emitter breaks at the next space after the column limit, so a line
	// can run past width by one word.
	longestWord := 0
	for _, word := range strings.Fields(longPlainScalar) {
		if len(word) > longestWord {
			longestWord = len(word)
		}
	}
	for _, line := range strings.Split(doc, "\n") {
		if line == "" {
			continue
		}
		if len(line) > width+longestWord {
			t.Fatalf("line exceeds width %d by more than one word: %q", width, line)
		}
	}
}

func TestPack_Indent_JSON(t *testing.T) {
	// Test indent values for JSON (default and custom)
	tests := []struct {
		name   string
		indent int
	}{
		{"default (2 spaces)", 2},
		{"1 space", 1},
		{"4 spaces", 4},
		{"8 spaces", 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fyaml.Pack(context.Background(), testOptsWithIndent("../../testdata/simple/input", "json", false, false, tt.indent))
			if err != nil {
				t.Fatalf("pack() error = %v", err)
			}

			resultStr := string(result)
			indentStr := strings.Repeat(" ", tt.indent)
			expectedPrefix := indentStr + `"entities": {`

			if !strings.Contains(resultStr, expectedPrefix) {
				t.Errorf("pack() JSON output should use %d-space indent. Expected line starting with %q. Got:\n%s", tt.indent, expectedPrefix, resultStr)
			}
		})
	}
}

func TestPack_Indent_Invalid(t *testing.T) {
	// Test that invalid indent values are rejected
	// Note: 0 is valid and defaults to 2, only negative values are invalid
	tests := []struct {
		name   string
		indent int
	}{
		{"negative", -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fyaml.Pack(context.Background(), testOptsWithIndent("../../testdata/simple/input", "yaml", false, false, tt.indent))
			if err == nil {
				t.Error("Pack() should return error for invalid indent")
			}
			if !errors.Is(err, fyaml.ErrInvalidIndent) {
				t.Errorf("error should be ErrInvalidIndent, got: %v", err)
			}
		})
	}
}

func TestPack_NonStringKeys_Canonical(t *testing.T) {
	// Bug fix: canonical mode would fail with mapstructure.Decode error on non-string keys
	tmpDir := createTestDir(t, map[string]string{
		"test.yml": `123: "numeric key"
true: "boolean key"
nested:
  456: "nested numeric"`,
	}, nil)

	// Before the fix, this would error with: mapstructure decode error on non-string key
	_, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false, "canonical"))
	assertNoError(t, err)
}

func TestPack_NonStringKeys_Preserve_JSON(t *testing.T) {
	// Bug fix: preserve mode + JSON would fail with "unsupported type: map[interface{}]interface{}"
	tmpDir := createTestDir(t, map[string]string{
		"test.yml": `123: "numeric key"
true: "boolean key"
nested:
  456: "nested numeric"`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "json", false, false, "preserve"))
	assertNoError(t, err)

	// Verify it's valid JSON (the bug was json.Marshal failing entirely)
	var jsonData interface{}
	if err := json.Unmarshal(result, &jsonData); err != nil {
		t.Errorf("Output is not valid JSON: %v", err)
	}
}

func TestPack_DeepMerge_Canonical(t *testing.T) {
	// Test deep merge in canonical mode with nested maps
	tmpDir := createTestDir(t, map[string]string{
		"@base.yml": `config:
  setting1: value1
  setting2: value2
  nested:
    a: 1
    b: 2`,
		"@override.yml": `config:
  setting3: value3
  nested:
    c: 3`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOptsWithMerge(tmpDir, "yaml", false, false, "deep", "canonical"))
	assertNoError(t, err)

	resultStr := string(result)

	// In deep merge, values from both files should exist
	if !strings.Contains(resultStr, "setting1: value1") {
		t.Error("Deep merge should preserve setting1 from base file")
	}
	if !strings.Contains(resultStr, "setting2: value2") {
		t.Error("Deep merge should preserve setting2 from base file")
	}
	if !strings.Contains(resultStr, "setting3: value3") {
		t.Error("Deep merge should include setting3 from override file")
	}

	// Nested map should be merged recursively
	if !strings.Contains(resultStr, "a: 1") {
		t.Error("Deep merge should preserve 'a' from base file")
	}
	if !strings.Contains(resultStr, "b: 2") {
		t.Error("Deep merge should preserve 'b' from base file")
	}
	if !strings.Contains(resultStr, "c: 3") {
		t.Error("Deep merge should include 'c' from override file")
	}
}

func TestPack_DeepMerge_Preserve(t *testing.T) {
	// Test deep merge in preserve mode with nested maps
	tmpDir := createTestDir(t, map[string]string{
		"@base.yml": `config:
  setting1: value1
  setting2: value2
  nested:
    a: 1
    b: 2`,
		"@override.yml": `config:
  setting3: value3
  nested:
    c: 3`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOptsWithMerge(tmpDir, "yaml", false, false, "deep", "preserve"))
	assertNoError(t, err)

	resultStr := string(result)

	// In deep merge, values from both files should exist
	if !strings.Contains(resultStr, "setting1: value1") {
		t.Error("Deep merge should preserve setting1 from base file")
	}
	if !strings.Contains(resultStr, "setting2: value2") {
		t.Error("Deep merge should preserve setting2 from base file")
	}
	if !strings.Contains(resultStr, "setting3: value3") {
		t.Error("Deep merge should include setting3 from override file")
	}

	// Nested map should be merged recursively
	if !strings.Contains(resultStr, "a: 1") {
		t.Error("Deep merge should preserve 'a' from base file")
	}
	if !strings.Contains(resultStr, "b: 2") {
		t.Error("Deep merge should preserve 'b' from base file")
	}
	if !strings.Contains(resultStr, "c: 3") {
		t.Error("Deep merge should include 'c' from override file")
	}
}

func TestPack_ShallowMerge_Default(t *testing.T) {
	// Test that default (shallow) merge replaces entire nested maps
	tmpDir := createTestDir(t, map[string]string{
		"@base.yml": `config:
  setting1: value1
  setting2: value2
  nested:
    a: 1
    b: 2`,
		"@override.yml": `config:
  setting3: value3
  nested:
    c: 3`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false, "canonical"))
	assertNoError(t, err)

	resultStr := string(result)

	// In shallow merge (default), later file completely replaces earlier one
	if strings.Contains(resultStr, "setting1:") {
		t.Error("Shallow merge (default) should replace entire map - setting1 should not exist")
	}
	if strings.Contains(resultStr, "setting2:") {
		t.Error("Shallow merge (default) should replace entire map - setting2 should not exist")
	}
	if !strings.Contains(resultStr, "setting3: value3") {
		t.Error("Shallow merge should include values from later file")
	}

	// Nested map should also be completely replaced
	if strings.Contains(resultStr, "a: 1") {
		t.Error("Shallow merge should replace nested map - 'a' should not exist")
	}
	if strings.Contains(resultStr, "b: 2") {
		t.Error("Shallow merge should replace nested map - 'b' should not exist")
	}
	if !strings.Contains(resultStr, "c: 3") {
		t.Error("Shallow merge should include nested values from later file")
	}
}

func TestPack_NonStringKeys_Canonical_YAML_Preserved(t *testing.T) {
	// Test that non-string keys are preserved in canonical YAML output
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `123: numeric key
true: boolean key
string_key: string value`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false, "canonical"))
	assertNoError(t, err)

	resultStr := string(result)

	// Numeric key should be preserved as number (not quoted as "123")
	if !strings.Contains(resultStr, "123:") {
		t.Errorf("Non-string numeric key should be preserved. Got:\n%s", resultStr)
	}
	// Should not be quoted
	if strings.Contains(resultStr, `"123":`) {
		t.Errorf("Numeric key should not be quoted as string. Got:\n%s", resultStr)
	}

	// Boolean key should be preserved
	if !strings.Contains(resultStr, "true:") {
		t.Errorf("Non-string boolean key should be preserved. Got:\n%s", resultStr)
	}

	// String key should work normally
	if !strings.Contains(resultStr, "string_key:") {
		t.Errorf("String key should be preserved. Got:\n%s", resultStr)
	}
}

func TestPack_NonStringKeys_Canonical_JSON_Normalized(t *testing.T) {
	// Test that non-string keys are normalized to strings for JSON output
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `123: numeric key
true: boolean key
string_key: string value`,
	}, nil)

	result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "json", false, false, "canonical"))
	assertNoError(t, err)

	resultStr := string(result)

	// JSON requires string keys, so numeric key should be converted to string "123"
	if !strings.Contains(resultStr, `"123":`) {
		t.Errorf("Numeric key should be normalized to string for JSON. Got:\n%s", resultStr)
	}

	// Boolean key should be converted to string "true"
	if !strings.Contains(resultStr, `"true":`) {
		t.Errorf("Boolean key should be normalized to string for JSON. Got:\n%s", resultStr)
	}

	// String key should be quoted
	if !strings.Contains(resultStr, `"string_key":`) {
		t.Errorf("String key should be quoted in JSON. Got:\n%s", resultStr)
	}
}

func TestPack_CrossFileAnchors(t *testing.T) {
	// Test cross-file anchor resolution
	tmpDir := createTestDir(t, map[string]string{
		"definitions/steps/lint.yml": `step: &lint_step
  name: Lint
  script:
    - echo "linting"`,
		"definitions/steps/build.yml": `step: &build_step
  name: Build
  script:
    - echo "building"`,
		"pipelines/branches/main.yml": `main:
  - step: *lint_step
  - step: *build_step`,
	}, nil)

	opts := testOpts(tmpDir, "yaml", false, false, "canonical")
	opts.Anchors = fyaml.AnchorsGlobal

	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)

	resultStr := string(result)

	// Verify that aliases were resolved (should contain the actual step content)
	if !strings.Contains(resultStr, "name: Lint") {
		t.Errorf("Expected resolved lint step content. Got:\n%s", resultStr)
	}
	if !strings.Contains(resultStr, "name: Build") {
		t.Errorf("Expected resolved build step content. Got:\n%s", resultStr)
	}

	// Verify that anchor definitions are not in the output (should be filtered)
	if strings.Contains(resultStr, "_xfa_") {
		t.Errorf("Anchor definition keys should be filtered out. Got:\n%s", resultStr)
	}

	// Verify pipelines.branches.main exists and has steps
	if !strings.Contains(resultStr, "pipelines:") {
		t.Errorf("Expected pipelines key. Got:\n%s", resultStr)
	}
	if !strings.Contains(resultStr, "branches:") {
		t.Errorf("Expected branches key. Got:\n%s", resultStr)
	}
	if !strings.Contains(resultStr, "main:") {
		t.Errorf("Expected main key. Got:\n%s", resultStr)
	}
}

func TestPack_Chroot_IncludeFromOutsideDir(t *testing.T) {
	// Test that includes from outside DIR but within Chroot work
	projectRoot := t.TempDir()

	// Create shared includes directory outside the pack directory
	sharedDir := filepath.Join(projectRoot, "shared-includes")
	if err := os.MkdirAll(sharedDir, 0700); err != nil {
		t.Fatalf("Failed to create shared directory: %v", err)
	}
	sharedFile := filepath.Join(sharedDir, "common.yaml")
	if err := os.WriteFile(sharedFile, []byte("shared: value\ncommon: data"), 0600); err != nil {
		t.Fatalf("Failed to create shared file: %v", err)
	}

	// Create config directory to pack
	configDir := filepath.Join(projectRoot, "config1")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}
	configFile := filepath.Join(configDir, "app.yaml")
	// Include file from outside configDir but within projectRoot
	if err := os.WriteFile(configFile, []byte("app: !include ../shared-includes/common.yaml\nlocal: data"), 0600); err != nil {
		t.Fatalf("Failed to create config file: %v", err)
	}

	// Pack with chroot set to project root
	opts := testOpts(configDir, "yaml", true, false)
	opts.Chroot = projectRoot
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)

	resultStr := string(result)
	// Should include the shared content
	if !strings.Contains(resultStr, "shared: value") {
		t.Errorf("Expected shared content. Got:\n%s", resultStr)
	}
	if !strings.Contains(resultStr, "common: data") {
		t.Errorf("Expected common content. Got:\n%s", resultStr)
	}
	// Should also include local content
	if !strings.Contains(resultStr, "local: data") {
		t.Errorf("Expected local content. Got:\n%s", resultStr)
	}
}

func TestPack_Chroot_IncludeFromOutsideChrootFails(t *testing.T) {
	// Test that includes from outside Chroot fail
	projectRoot := t.TempDir()

	// Create a directory outside the chroot
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.yaml")
	if err := os.WriteFile(outsideFile, []byte("secret: data"), 0600); err != nil {
		t.Fatalf("Failed to create outside file: %v", err)
	}

	// Create config directory to pack
	configDir := filepath.Join(projectRoot, "config1")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}
	configFile := filepath.Join(configDir, "app.yaml")
	// Try to include file from outside chroot
	relPath, err := filepath.Rel(configDir, outsideFile)
	if err != nil {
		t.Fatalf("Failed to calculate relative path: %v", err)
	}
	if err := os.WriteFile(configFile, []byte(fmt.Sprintf("app: !include %s", relPath)), 0600); err != nil {
		t.Fatalf("Failed to create config file: %v", err)
	}

	// Pack with chroot set to project root (not including outsideDir)
	opts := testOpts(configDir, "yaml", true, false)
	opts.Chroot = projectRoot
	_, err = fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error for include outside chroot")
	}
	if !strings.Contains(err.Error(), "outside the chroot") {
		t.Errorf("Expected 'outside the chroot' error, got: %v", err)
	}
}

func TestPack_Chroot_DefaultsToDir(t *testing.T) {
	// Test that Chroot defaults to Dir when not set (backward compatibility)
	tmpDir := createTestDir(t, map[string]string{
		"app.yaml":             "app: !include includes/common.yaml\nlocal: data",
		"includes/common.yaml": "shared: value",
	}, nil)

	// Pack without setting Chroot
	opts := testOpts(tmpDir, "yaml", true, false)
	// Chroot should default to Dir (tmpDir)
	result, err := fyaml.Pack(context.Background(), opts)
	assertNoError(t, err)

	resultStr := string(result)
	// Should include the shared content
	if !strings.Contains(resultStr, "shared: value") {
		t.Errorf("Expected shared content. Got:\n%s", resultStr)
	}
	// Should also include local content
	if !strings.Contains(resultStr, "local: data") {
		t.Errorf("Expected local content. Got:\n%s", resultStr)
	}
}

func TestPack_DirectoryNamesKeepDots(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"v1.0/f.yml":  "from: v10\n",
		"v1.1/g.yml":  "from: v11\n",
		"a.b.c/g.yml": "from: abc\n",
		"1.0/y.yml":   "from: one\n",
		"dir/h.j.yml": "from: file\n",
	}, nil)

	for _, mode := range []string{"canonical", "preserve"} {
		t.Run(mode, func(t *testing.T) {
			result, err := fyaml.Pack(context.Background(), testOpts(tmpDir, "yaml", false, false, mode))
			assertNoError(t, err)
			got := string(result)

			for _, want := range []string{
				"v1.0:\n",
				"v1.1:\n",
				"a.b.c:\n",
				"'1.0':\n",
				"h.j:\n",
				"from: v10\n",
				"from: v11\n",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("%s output missing %q:\n%s", mode, want, got)
				}
			}
			for _, bad := range []string{"v1:\n", "a.b:\n", "'1':\n"} {
				if strings.Contains(got, bad) {
					t.Errorf("%s output still strips a directory name (%q):\n%s", mode, bad, got)
				}
			}
		})
	}
}
