package fyaml_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

// Helper to create PackOptions for tests.
func testOpts(dir string, format fyaml.Format, enableIncludes, convertBooleans bool, mode fyaml.Mode, mergeStrategy fyaml.MergeStrategy) fyaml.PackOptions {
	return fyaml.PackOptions{
		Dir:         dir,
		Format:      format,
		Includes:    includesSetting(enableIncludes),
		YAMLVersion: yamlVersionSetting(convertBooleans),
		Indent:      2,
		Mode:        mode,
		Merge:       mergeStrategy,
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

// Helper to create a test directory with files.
func createTestDir(t *testing.T, files map[string]string) string {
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
	return tmpDir
}

func TestPack_Basic(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"entities/item1.yml": `entity:
  id: example1
  attributes:
    name: sample name`,
		"entities/item2.yml": `entity:
  id: example2
  attributes:
    name: another name`,
	})

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() returned empty result")
	}

	// Verify basic structure
	resultStr := string(result)
	if !strings.Contains(resultStr, "entities:") {
		t.Error("result should contain 'entities:'")
	}
	if !strings.Contains(resultStr, "item1:") {
		t.Error("result should contain 'item1:'")
	}
	if !strings.Contains(resultStr, "item2:") {
		t.Error("result should contain 'item2:'")
	}
}

func TestPack_EmptyDirectory(t *testing.T) {
	dir := t.TempDir()

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	if len(result) != 0 {
		t.Errorf("Pack() for empty directory should return empty bytes, got %d bytes", len(result))
	}
}

func TestPack_EmptyDirectory_JSON(t *testing.T) {
	dir := t.TempDir()

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatJSON, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	expected := "null\n"
	if string(result) != expected {
		t.Errorf("Pack() for empty directory with JSON format = %q, want %q", string(result), expected)
	}
}

func TestPack_InvalidDirectory(t *testing.T) {
	_, err := fyaml.Pack(context.Background(), testOpts("/nonexistent/path", fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err == nil {
		t.Error("Pack() should return error for nonexistent directory")
	}
}

func TestPack_InvalidFormat(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Format = fyaml.Format("invalid")

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid format")
	}
	if !errors.Is(err, fyaml.ErrInvalidFormat) {
		t.Errorf("error should be ErrInvalidFormat, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"invalid"`) {
		t.Errorf("error should quote the invalid format, got: %v", err)
	}
}

func TestPack_InvalidMode(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Mode = fyaml.Mode("invalid")

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid mode")
	}
	if !errors.Is(err, fyaml.ErrInvalidMode) {
		t.Errorf("error should be ErrInvalidMode, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"invalid"`) {
		t.Errorf("error should quote the invalid mode, got: %v", err)
	}
}

func TestPack_InvalidMergeStrategy(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Merge = fyaml.MergeStrategy("invalid")

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid merge strategy")
	}
	if !errors.Is(err, fyaml.ErrInvalidMergeStrategy) {
		t.Errorf("error should be ErrInvalidMergeStrategy, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"invalid"`) {
		t.Errorf("error should quote the invalid merge strategy, got: %v", err)
	}
}

func TestPack_InvalidIndent(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Indent = -1

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid indent")
	}
	if !errors.Is(err, fyaml.ErrInvalidIndent) {
		t.Errorf("error should be ErrInvalidIndent, got: %v", err)
	}
}

func TestPack_YAMLIndentRange(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": "key: value",
	})
	for _, indent := range []int{1, 10} {
		opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
		opts.Indent = indent
		_, err := fyaml.Pack(context.Background(), opts)
		if err == nil {
			t.Errorf("Pack() should reject YAML indent %d", indent)
			continue
		}
		if !errors.Is(err, fyaml.ErrInvalidIndent) {
			t.Errorf("YAML indent %d: error should be ErrInvalidIndent, got: %v", indent, err)
		}
		if !strings.Contains(err.Error(), "2-9") {
			t.Errorf("YAML indent %d: error should mention 2-9, got: %v", indent, err)
		}
	}

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Indent = 9
	if _, err := fyaml.Pack(context.Background(), opts); err != nil {
		t.Errorf("Pack() should accept YAML indent 9, got: %v", err)
	}
}

func TestPack_JSONIndentRange(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": "key: value",
	})
	for _, indent := range []int{1, 10} {
		opts := testOpts(dir, fyaml.FormatJSON, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
		opts.Indent = indent
		if _, err := fyaml.Pack(context.Background(), opts); err != nil {
			t.Errorf("Pack() should accept JSON indent %d, got: %v", indent, err)
		}
	}
}

func TestPack_InvalidQuote(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Quote = fyaml.Quote("bogus")

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Fatal("Pack() should return error for invalid quote")
	}
	if !errors.Is(err, fyaml.ErrInvalidQuote) {
		t.Errorf("error should be ErrInvalidQuote, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"bogus"`) {
		t.Errorf("error should quote the invalid quote, got: %v", err)
	}
	for _, want := range []string{"single", "double", "legacy"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should list valid quote values, got: %v", err)
			break
		}
	}
}

func TestPack_EmptyDir(t *testing.T) {
	opts := fyaml.PackOptions{}
	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for empty directory")
	}
	if !errors.Is(err, fyaml.ErrDirectoryRequired) {
		t.Errorf("error should be ErrDirectoryRequired, got: %v", err)
	}
}

func TestPack_Defaults(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key: value`,
	})

	// Test with zero values - should use defaults
	opts := fyaml.PackOptions{
		Dir: dir,
	}

	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() with defaults error = %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}

	// Verify it's YAML (default format)
	resultStr := string(result)
	if !strings.Contains(resultStr, "key:") || !strings.Contains(resultStr, "value") {
		t.Errorf("result should be YAML, got: %q", resultStr)
	}
}

func TestPack_JSONFormat(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key: value`,
	})

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatJSON, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	resultStr := string(result)
	// JSON should start with { or contain "key"
	if !strings.Contains(resultStr, `"key"`) {
		t.Errorf("result should be JSON, got: %q", resultStr)
	}
}

func TestPack_WithLogger(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key: value`,
	})

	var logOutput strings.Builder
	log := fyaml.NewLogger(&logOutput, true)

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Logger = log

	_, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	// Logger should have been called
	if logOutput.Len() == 0 {
		t.Error("Logger should have been called")
	}
}

func TestPack_NilLogger(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key: value`,
	})

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Logger = nil

	// Should not panic
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}
}

func TestPack_ModePreserve(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `# Comment
zebra: value-z
alpha: value-a`,
	})

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	resultStr := string(result)
	// Preserve mode should maintain order (zebra before alpha)
	zebraPos := strings.Index(resultStr, "zebra")
	alphaPos := strings.Index(resultStr, "alpha")
	if zebraPos == -1 || alphaPos == -1 {
		t.Fatalf("result should contain both keys, got: %q", resultStr)
	}
	if zebraPos > alphaPos {
		t.Error("Preserve mode should maintain key order (zebra before alpha)")
	}
}

func TestPack_MergeDeep(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@base.yml": `config:
  setting1: value1
  nested:
    a: 1
    b: 2`,
		"@override.yml": `config:
  setting2: value2
  nested:
    c: 3`,
	})

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeDeep))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	resultStr := string(result)
	// Deep merge should combine nested maps
	if !strings.Contains(resultStr, "setting1") {
		t.Error("Deep merge should preserve setting1")
	}
	if !strings.Contains(resultStr, "setting2") {
		t.Error("Deep merge should include setting2")
	}
	if !strings.Contains(resultStr, "a:") || !strings.Contains(resultStr, "b:") {
		t.Error("Deep merge should preserve nested values a and b")
	}
	if !strings.Contains(resultStr, "c:") {
		t.Error("Deep merge should include nested value c")
	}
}

func TestPack_EnableIncludes(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"shared/defaults.yml": `timeout: 30
retries: 3`,
		"entities/item1.yml": `entity:
  id: example1
  config: !include ../shared/defaults.yml`,
	})

	tests := []struct {
		name     string
		includes fyaml.Includes
		want     string
	}{
		{"unset", "", "config:\n        timeout: 30\n        retries: 3"},
		{"on", fyaml.IncludesOn, "config:\n        timeout: 30\n        retries: 3"},
		{"off", fyaml.IncludesOff, "config: !include ../shared/defaults.yml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve, Includes: tt.includes})
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if !strings.Contains(string(result), tt.want) {
				t.Errorf("output missing %q, got:\n%s", tt.want, result)
			}
		})
	}
}

func TestPack_InvalidIncludes(t *testing.T) {
	for _, value := range []fyaml.Includes{"invalid", "false", "ON"} {
		t.Run(string(value), func(t *testing.T) {
			_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: t.TempDir(), Includes: value})
			if !errors.Is(err, fyaml.ErrInvalidIncludes) {
				t.Errorf("error = %v, want ErrInvalidIncludes", err)
			}
			if err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", value)) {
				t.Errorf("error should quote the invalid includes value, got: %v", err)
			}
		})
	}
}

func TestPack_InvalidIndentLists(t *testing.T) {
	for _, value := range []fyaml.IndentLists{"invalid", "true", "ON"} {
		t.Run(string(value), func(t *testing.T) {
			_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: t.TempDir(), IndentLists: value})
			if !errors.Is(err, fyaml.ErrInvalidIndentLists) {
				t.Errorf("error = %v, want ErrInvalidIndentLists", err)
			}
			if err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", value)) {
				t.Errorf("error should quote the invalid indent-lists value, got: %v", err)
			}
		})
	}
}

func TestPack_DefaultStyle(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"items.yml":  "items:\n  - name: first\n",
		"dir/no.yml": "flag: no\n",
	})

	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	want := "dir:\n  'no':\n    flag: no\nitems:\n- name: first\n"
	if string(got) != want {
		t.Fatalf("default style\ngot:\n%s\nwant:\n%s", got, want)
	}

	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, IndentLists: fyaml.IndentListsOn, Quote: fyaml.QuoteLegacy})
	if err != nil {
		t.Fatal(err)
	}
	want = "dir:\n  \"no\":\n    flag: no\nitems:\n  - name: first\n"
	if string(got) != want {
		t.Fatalf("v1 style\ngot:\n%s\nwant:\n%s", got, want)
	}

	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "items:\n- name: first\n") {
		t.Fatalf("preserve default should use compact sequences, got:\n%s", got)
	}
	if !strings.Contains(string(got), "  'no':\n") {
		t.Fatalf("preserve default should quote filename keys that YAML would misread, got:\n%s", got)
	}
}

func TestPack_ConvertBooleans(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": `enabled: on
active: yes`,
	})

	result, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, true, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	resultStr := string(result)
	// Boolean conversion should convert on/yes to true
	if strings.Contains(resultStr, "enabled: on") {
		t.Error("Boolean conversion should convert 'on' to 'true'")
	}
	if strings.Contains(resultStr, "active: yes") {
		t.Error("Boolean conversion should convert 'yes' to 'true'")
	}
	if !strings.Contains(resultStr, "enabled: true") {
		t.Error("Result should contain 'enabled: true'")
	}
	if !strings.Contains(resultStr, "active: true") {
		t.Error("Result should contain 'active: true'")
	}
}

func TestPack_CustomIndent(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key:
  nested: value`,
	})

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Indent = 4

	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	// Verify indentation (4 spaces instead of 2)
	resultStr := string(result)
	lines := strings.Split(resultStr, "\n")
	found4SpaceIndent := false
	for _, line := range lines {
		if strings.HasPrefix(line, "    nested:") {
			found4SpaceIndent = true
			break
		}
	}
	if !found4SpaceIndent {
		t.Error("Custom indent of 4 should be used")
	}
}

func TestCheck_Matching(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir}
	packed, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	err = fyaml.Check(context.Background(), opts, packed)
	if err != nil {
		t.Errorf("Check() with matching content should not return error, got: %v", err)
	}
}

func TestCheck_Mismatch(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir}
	expected := []byte("key: different\n")

	err := fyaml.Check(context.Background(), opts, expected)
	if err == nil {
		t.Error("Check() with mismatched content should return error")
	}
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("Check() should return ErrCheckMismatch, got: %v", err)
	}
}

func TestCheck_EmptyYAML(t *testing.T) {
	// Empty YAML output is empty bytes
	dir := t.TempDir()
	opts := fyaml.PackOptions{Dir: dir, Format: fyaml.FormatYAML}

	err := fyaml.Check(context.Background(), opts, []byte{})
	if err != nil {
		t.Errorf("Check() with empty YAML should not return error, got: %v", err)
	}
}

func TestCheck_EmptyJSON(t *testing.T) {
	// Empty JSON output is normalized to "null\n"
	dir := t.TempDir()
	opts := fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON}

	err := fyaml.Check(context.Background(), opts, []byte{})
	if err != nil {
		t.Errorf("Check() with empty JSON (normalized) should not return error, got: %v", err)
	}
}

func TestCheck_EmptyJSONMismatch(t *testing.T) {
	// If packed output is not "null\n" but expected is empty, should mismatch
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON}

	err := fyaml.Check(context.Background(), opts, []byte{})
	if err == nil {
		t.Error("Check() with non-empty packed output and empty expected should return error")
	}
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("Check() should return ErrCheckMismatch, got: %v", err)
	}
}

func TestCheck_JSONFormat(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON}
	packed, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	err = fyaml.Check(context.Background(), opts, packed)
	if err != nil {
		t.Errorf("Check() with matching JSON should not return error, got: %v", err)
	}
}

func TestPack_ValidateYAML_PreserveMode_InvalidAnchors(t *testing.T) {
	// Create a scenario where aliases appear before anchor definitions
	// This will produce invalid YAML in preserve mode
	dir := createTestDir(t, map[string]string{
		"entities/item1.yml": `entity:
  id: example1
  config: *common_defaults
  template: *common_template`,
		"shared/defaults.yml": `defaults: &common_defaults
  timeout: 30
  retries: 3`,
		"shared/templates.yml": `template: &common_template
  name: Common Template
  timeout: 30`,
	})

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow)
	opts.Anchors = fyaml.AnchorsGlobal

	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil {
		t.Fatal("Pack() should return error for invalid YAML (aliases before anchors)")
	}

	// Verify error message contains helpful context
	errMsg := err.Error()
	if !strings.Contains(errMsg, "output YAML is invalid") {
		t.Errorf("Error message should mention invalid YAML, got: %q", errMsg)
	}
	if !strings.Contains(errMsg, "Enable --verbose flag to see the invalid YAML content") {
		t.Errorf("Error message should mention --verbose flag, got: %q", errMsg)
	}
	if !strings.Contains(errMsg, "anchor definitions must appear before their aliases") {
		t.Errorf("Error message should mention anchor definitions must appear before their aliases, got: %q", errMsg)
	}
}

func TestPack_ValidateYAML_PreserveMode_ValidYAML(t *testing.T) {
	// Create a scenario where anchors appear before aliases (valid)
	dir := createTestDir(t, map[string]string{
		"@anchors.yml": `common_defaults: &common_defaults
  timeout: 30
  retries: 3
common_template: &common_template
  name: Common Template
  timeout: 30`,
		"entities/item1.yml": `entity:
  id: example1
  config: *common_defaults
  template: *common_template`,
	})

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow)
	opts.Anchors = fyaml.AnchorsGlobal

	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() should succeed with valid YAML, got error: %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}
}

func TestPack_ValidateYAML_CanonicalMode_NoValidation(t *testing.T) {
	// Canonical mode should not trigger validation (always produces valid YAML)
	// Even with invalid anchor ordering, canonical mode expands aliases
	dir := createTestDir(t, map[string]string{
		"entities/item1.yml": `entity:
  id: example1
  config: *common_defaults
  template: *common_template`,
		"shared/defaults.yml": `defaults: &common_defaults
  timeout: 30
  retries: 3`,
		"shared/templates.yml": `template: &common_template
  name: Common Template
  timeout: 30`,
	})

	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Anchors = fyaml.AnchorsGlobal

	// Should succeed - canonical mode expands aliases, so no ordering issues
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() in canonical mode should succeed, got error: %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}
}

func TestPack_ValidateYAML_JSONFormat_NoValidation(t *testing.T) {
	// JSON format should not trigger validation (always produces valid JSON)
	dir := createTestDir(t, map[string]string{
		"entities/item1.yml": `entity:
  id: example1
  config: *common_defaults
  template: *common_template`,
		"shared/defaults.yml": `defaults: &common_defaults
  timeout: 30
  retries: 3`,
		"shared/templates.yml": `template: &common_template
  name: Common Template
  timeout: 30`,
	})

	opts := testOpts(dir, fyaml.FormatJSON, false, false, fyaml.ModePreserve, fyaml.MergeShallow)
	opts.Anchors = fyaml.AnchorsGlobal

	// Should succeed - JSON format expands aliases, so no ordering issues
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() with JSON format should succeed, got error: %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}
}

// testLogger keeps debug and warning lines for tests.
type testLogger struct {
	debug strings.Builder
	warn  strings.Builder
}

func (l *testLogger) Debugf(format string, args ...interface{}) {
	fmt.Fprintf(&l.debug, format+"\n", args...)
}

func (l *testLogger) Warnf(format string, args ...interface{}) {
	fmt.Fprintf(&l.warn, format+"\n", args...)
}

func (l *testLogger) String() string {
	return l.debug.String() + l.warn.String()
}

func (l *testLogger) lines() []string {
	text := strings.TrimSuffix(l.warn.String(), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
