package fyaml

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Helper to create PackOptions for tests.
func testOpts(dir string, format Format, enableIncludes, convertBooleans bool, mode Mode, mergeStrategy MergeStrategy) PackOptions {
	return PackOptions{
		Dir:             dir,
		Format:          format,
		EnableIncludes:  enableIncludes,
		ConvertBooleans: convertBooleans,
		Indent:          2,
		Mode:            mode,
		MergeStrategy:   mergeStrategy,
	}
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

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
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

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	if len(result) != 0 {
		t.Errorf("Pack() for empty directory should return empty bytes, got %d bytes", len(result))
	}
}

func TestPack_EmptyDirectory_JSON(t *testing.T) {
	dir := t.TempDir()

	result, err := Pack(context.Background(), testOpts(dir, FormatJSON, false, false, ModeCanonical, MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	expected := "null\n"
	if string(result) != expected {
		t.Errorf("Pack() for empty directory with JSON format = %q, want %q", string(result), expected)
	}
}

func TestPack_InvalidDirectory(t *testing.T) {
	_, err := Pack(context.Background(), testOpts("/nonexistent/path", FormatYAML, false, false, ModeCanonical, MergeShallow))
	if err == nil {
		t.Error("Pack() should return error for nonexistent directory")
	}
}

func TestPack_InvalidFormat(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Format = Format("invalid")

	_, err := Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid format")
	}
	if !errors.Is(err, ErrInvalidFormat) {
		t.Errorf("error should be ErrInvalidFormat, got: %v", err)
	}
}

func TestPack_InvalidMode(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Mode = Mode("invalid")

	_, err := Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid mode")
	}
	if !errors.Is(err, ErrInvalidMode) {
		t.Errorf("error should be ErrInvalidMode, got: %v", err)
	}
}

func TestPack_InvalidMergeStrategy(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.MergeStrategy = MergeStrategy("invalid")

	_, err := Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid merge strategy")
	}
	if !errors.Is(err, ErrInvalidMergeStrategy) {
		t.Errorf("error should be ErrInvalidMergeStrategy, got: %v", err)
	}
}

func TestPack_InvalidIndent(t *testing.T) {
	dir := t.TempDir()
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Indent = -1

	_, err := Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for invalid indent")
	}
	if !errors.Is(err, ErrInvalidIndent) {
		t.Errorf("error should be ErrInvalidIndent, got: %v", err)
	}
}

func TestPack_EmptyDir(t *testing.T) {
	opts := PackOptions{}
	_, err := Pack(context.Background(), opts)
	if err == nil {
		t.Error("Pack() should return error for empty directory")
	}
	if !errors.Is(err, ErrDirectoryRequired) {
		t.Errorf("error should be ErrDirectoryRequired, got: %v", err)
	}
}

func TestPack_Defaults(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"test.yml": `key: value`,
	})

	// Test with zero values - should use defaults
	opts := PackOptions{
		Dir: dir,
	}

	result, err := Pack(context.Background(), opts)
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

	result, err := Pack(context.Background(), testOpts(dir, FormatJSON, false, false, ModeCanonical, MergeShallow))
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
	log := NewLogger(&logOutput, true)

	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Logger = log

	_, err := Pack(context.Background(), opts)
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

	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Logger = nil

	// Should not panic
	result, err := Pack(context.Background(), opts)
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

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow))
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

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeDeep))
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

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, true, false, ModeCanonical, MergeShallow))
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}

	resultStr := string(result)
	// Include should be processed
	if strings.Contains(resultStr, "!include") {
		t.Error("Include directive should be processed, not left as literal")
	}
	if !strings.Contains(resultStr, "timeout:") || !strings.Contains(resultStr, "retries:") {
		t.Error("Included content should be present in output")
	}
}

func TestPack_ConvertBooleans(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": `enabled: on
active: yes`,
	})

	result, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, true, ModeCanonical, MergeShallow))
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

	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Indent = 4

	result, err := Pack(context.Background(), opts)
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

func TestParseFormat(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Format
		wantErr bool
		errType error
	}{
		{"yaml", "yaml", FormatYAML, false, nil},
		{"json", "json", FormatJSON, false, nil},
		{"invalid", "invalid", "", true, ErrInvalidFormat},
		{"empty", "", "", true, ErrInvalidFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFormat(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseFormat() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseFormat() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseFormat() error = %v, want %v", err, tt.errType)
			}
		})
	}
}

func TestParseMode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Mode
		wantErr bool
		errType error
	}{
		{"canonical", "canonical", ModeCanonical, false, nil},
		{"preserve", "preserve", ModePreserve, false, nil},
		{"invalid", "invalid", "", true, ErrInvalidMode},
		{"empty", "", "", true, ErrInvalidMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseMode(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseMode() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseMode() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseMode() error = %v, want %v", err, tt.errType)
			}
		})
	}
}

func TestParseMergeStrategy(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    MergeStrategy
		wantErr bool
		errType error
	}{
		{"shallow", "shallow", MergeShallow, false, nil},
		{"deep", "deep", MergeDeep, false, nil},
		{"invalid", "invalid", "", true, ErrInvalidMergeStrategy},
		{"empty", "", "", true, ErrInvalidMergeStrategy},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseMergeStrategy(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseMergeStrategy() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseMergeStrategy() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseMergeStrategy() error = %v, want %v", err, tt.errType)
			}
		})
	}
}

func TestCheck_Matching(t *testing.T) {
	generated := []byte("key: value\n")
	expected := []byte("key: value\n")

	err := Check(generated, expected, CheckOptions{Format: FormatYAML})
	if err != nil {
		t.Errorf("Check() with matching content should not return error, got: %v", err)
	}
}

func TestCheck_Mismatch(t *testing.T) {
	generated := []byte("key: value\n")
	expected := []byte("key: different\n")

	err := Check(generated, expected, CheckOptions{Format: FormatYAML})
	if err == nil {
		t.Error("Check() with mismatched content should return error")
	}
	if !errors.Is(err, ErrCheckMismatch) {
		t.Errorf("Check() should return ErrCheckMismatch, got: %v", err)
	}
}

func TestCheck_EmptyYAML(t *testing.T) {
	// Empty YAML output is empty bytes
	generated := []byte{}
	expected := []byte{}

	err := Check(generated, expected, CheckOptions{Format: FormatYAML})
	if err != nil {
		t.Errorf("Check() with empty YAML should not return error, got: %v", err)
	}
}

func TestCheck_EmptyJSON(t *testing.T) {
	// Empty JSON output is normalized to "null\n"
	generated := []byte("null\n")
	expected := []byte{} // Empty

	err := Check(generated, expected, CheckOptions{Format: FormatJSON})
	if err != nil {
		t.Errorf("Check() with empty JSON (normalized) should not return error, got: %v", err)
	}
}

func TestCheck_EmptyJSONMismatch(t *testing.T) {
	// If generated is not "null\n" but expected is empty, should mismatch
	generated := []byte("key: value\n")
	expected := []byte{}

	err := Check(generated, expected, CheckOptions{Format: FormatJSON})
	if err == nil {
		t.Error("Check() with non-empty generated and empty expected should return error")
	}
	if !errors.Is(err, ErrCheckMismatch) {
		t.Errorf("Check() should return ErrCheckMismatch, got: %v", err)
	}
}

func TestCheck_JSONFormat(t *testing.T) {
	generated := []byte(`{"key": "value"}`)
	expected := []byte(`{"key": "value"}`)

	err := Check(generated, expected, CheckOptions{Format: FormatJSON})
	if err != nil {
		t.Errorf("Check() with matching JSON should not return error, got: %v", err)
	}
}

func TestNormalizeKeys(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected interface{}
	}{
		{
			name:     "primitive string",
			input:    "hello",
			expected: "hello",
		},
		{
			name:     "primitive number",
			input:    42,
			expected: 42,
		},
		{
			name:     "primitive boolean",
			input:    true,
			expected: true,
		},
		{
			name: "map with interface{} keys (numbers)",
			input: map[interface{}]interface{}{
				123:  "value1",
				456:  "value2",
				true: "value3",
			},
			expected: map[string]interface{}{
				"123":  "value1",
				"456":  "value2",
				"true": "value3",
			},
		},
		{
			name: "map with string keys",
			input: map[string]interface{}{
				"key1": "value1",
				"key2": 42,
			},
			expected: map[string]interface{}{
				"key1": "value1",
				"key2": 42,
			},
		},
		{
			name: "array of primitives",
			input: []interface{}{
				"string",
				123,
				true,
			},
			expected: []interface{}{
				"string",
				123,
				true,
			},
		},
		{
			name: "nested map with interface{} keys",
			input: map[interface{}]interface{}{
				"outer": map[interface{}]interface{}{
					123: "inner",
				},
			},
			expected: map[string]interface{}{
				"outer": map[string]interface{}{
					"123": "inner",
				},
			},
		},
		{
			name: "nested array with maps",
			input: []interface{}{
				map[interface{}]interface{}{
					1: "one",
					2: "two",
				},
				map[string]interface{}{
					"three": 3,
				},
			},
			expected: []interface{}{
				map[string]interface{}{
					"1": "one",
					"2": "two",
				},
				map[string]interface{}{
					"three": 3,
				},
			},
		},
		{
			name: "deeply nested structure",
			input: map[interface{}]interface{}{
				"level1": map[interface{}]interface{}{
					"level2": []interface{}{
						map[interface{}]interface{}{
							999: "deep",
						},
					},
				},
			},
			expected: map[string]interface{}{
				"level1": map[string]interface{}{
					"level2": []interface{}{
						map[string]interface{}{
							"999": "deep",
						},
					},
				},
			},
		},
		{
			name:     "empty map",
			input:    map[interface{}]interface{}{},
			expected: map[string]interface{}{},
		},
		{
			name:     "empty array",
			input:    []interface{}{},
			expected: []interface{}{},
		},
		{
			name: "map with float keys",
			input: map[interface{}]interface{}{
				3.14: "pi",
				2.71: "e",
			},
			expected: map[string]interface{}{
				"3.14": "pi",
				"2.71": "e",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeKeys(tt.input)

			// Use a helper to compare maps/slices deeply
			if !deepEqual(result, tt.expected) {
				t.Errorf("normalizeKeys() = %+v, want %+v", result, tt.expected)
			}
		})
	}
}

// deepEqual compares two values, handling maps and slices properly
func deepEqual(a, b interface{}) bool {
	switch aVal := a.(type) {
	case map[string]interface{}:
		bVal, ok := b.(map[string]interface{})
		if !ok {
			return false
		}
		if len(aVal) != len(bVal) {
			return false
		}
		for k, v := range aVal {
			if !deepEqual(v, bVal[k]) {
				return false
			}
		}
		return true
	case []interface{}:
		bVal, ok := b.([]interface{})
		if !ok {
			return false
		}
		if len(aVal) != len(bVal) {
			return false
		}
		for i := range aVal {
			if !deepEqual(aVal[i], bVal[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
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

	opts := testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow)
	opts.EnableAnchors = true

	_, err := Pack(context.Background(), opts)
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

	opts := testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow)
	opts.EnableAnchors = true

	result, err := Pack(context.Background(), opts)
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

	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.EnableAnchors = true

	// Should succeed - canonical mode expands aliases, so no ordering issues
	result, err := Pack(context.Background(), opts)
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

	opts := testOpts(dir, FormatJSON, false, false, ModePreserve, MergeShallow)
	opts.EnableAnchors = true

	// Should succeed - JSON format expands aliases, so no ordering issues
	result, err := Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() with JSON format should succeed, got error: %v", err)
	}

	if len(result) == 0 {
		t.Error("Pack() should return non-empty result")
	}
}

const yaml12Doc = "%YAML 1.2\n---\nname: svc\nport: 80\n"
const yaml12Want = "name: svc\nport: 80\n"

func TestPack_YAML12Directive(t *testing.T) {
	for _, mode := range []Mode{ModePreserve, ModeCanonical} {
		t.Run(string(mode), func(t *testing.T) {
			dir := createTestDir(t, map[string]string{"svc.yml": yaml12Doc})
			got, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, mode, MergeShallow))
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if string(got) != yaml12Want {
				t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
			}
		})
	}
}

func TestPack_YAML12Directive_Anchors(t *testing.T) {
	files := map[string]string{
		"defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
		"svc.yml":  "%YAML 1.2\n---\nname: svc\ncfg: *shared\n",
	}
	for _, mode := range []Mode{ModePreserve, ModeCanonical} {
		t.Run(string(mode), func(t *testing.T) {
			dir := createTestDir(t, files)
			opts := testOpts(dir, FormatYAML, false, false, mode, MergeShallow)
			opts.EnableAnchors = true
			got, err := Pack(context.Background(), opts)
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			out := string(got)
			if !strings.Contains(out, "name: svc") || !strings.Contains(out, "timeout: 30") {
				t.Fatalf("output = %s", out)
			}
		})
	}
}

func TestPack_YAML12Directive_Includes(t *testing.T) {
	t.Run("unmarshal path", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"pack/svc.yml": "%YAML 1.2\n---\nname: svc\nextra: !include ../piece.yml\n",
			"piece.yml":    "%YAML 1.2\n---\nport: 80\n",
		})
		opts := testOpts(filepath.Join(root, "pack"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Chroot = root
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		want := "extra:\n  port: 80\nname: svc\n"
		if string(got) != want {
			t.Fatalf("output =\n%q\nwant\n%q", got, want)
		}
	})

	t.Run("load path with anchors", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"pack/defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
			"pack/svc.yml":  "%YAML 1.2\n---\nname: svc\nextra: !include ../piece.yml\n",
			"piece.yml":     "%YAML 1.2\n---\nvalue: *shared\n",
		})
		opts := testOpts(filepath.Join(root, "pack"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Chroot = root
		opts.EnableAnchors = true
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "name: svc") || !strings.Contains(out, "timeout: 30") {
			t.Fatalf("output = %s", out)
		}
	})
}

func TestPack_YAML12Directive_Shapes(t *testing.T) {
	t.Run("tag comment and preserve header", func(t *testing.T) {
		body := "# header\n\n%TAG !e! tag:example.com,2000:app/\n%YAML 1.2\n---\nname: svc\nport: 80\n"
		dir := createTestDir(t, map[string]string{"svc.yml": body})
		got, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "# header") || !strings.Contains(out, "name: svc") || !strings.Contains(out, "port: 80") {
			t.Fatalf("output = %s", out)
		}
	})

	t.Run("later document", func(t *testing.T) {
		body := "%YAML 1.2\n---\nname: svc\n...\n# later\n%YAML 1.2\n---\nport: 80\n"
		dir := createTestDir(t, map[string]string{"svc.yml": body})
		got, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("1.1 matches a file without the directive", func(t *testing.T) {
		plain := createTestDir(t, map[string]string{"svc.yml": "name: svc\nport: 80\n"})
		with := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.1\n---\nname: svc\nport: 80\n"})
		var buf bytes.Buffer
		opts := testOpts(with, FormatYAML, false, false, ModeCanonical, MergeShallow)
		opts.Logger = NewLogger(&buf, true)
		gotPlain, err := Pack(context.Background(), testOpts(plain, FormatYAML, false, false, ModeCanonical, MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		gotWith, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPlain, gotWith) {
			t.Fatalf("1.1 output changed\nplain %q\nwith %q", gotPlain, gotWith)
		}
		if strings.Contains(buf.String(), "%YAML") {
			t.Fatalf("1.1 should not log a directive line, got %s", buf.String())
		}
	})

	t.Run("crlf", func(t *testing.T) {
		dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\r\n---\r\nname: svc\r\nport: 80\r\n"})
		got, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("bom", func(t *testing.T) {
		dir := createTestDir(t, map[string]string{"svc.yml": "\uFEFF%YAML 1.2\n---\nname: svc\nport: 80\n"})
		got, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("scalar and block text stay", func(t *testing.T) {
		inner := "note: |\n  %YAML 1.2\nquote: \"%YAML 1.2\"\nname: svc\n"
		plain := createTestDir(t, map[string]string{"svc.yml": inner})
		with := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\n---\n" + inner})
		gotPlain, err := Pack(context.Background(), testOpts(plain, FormatYAML, false, false, ModeCanonical, MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		gotWith, err := Pack(context.Background(), testOpts(with, FormatYAML, false, false, ModeCanonical, MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPlain, gotWith) {
			t.Fatalf("directive changed scalar output\nplain %q\nwith %q", gotPlain, gotWith)
		}
		if !strings.Contains(string(gotWith), "%YAML 1.2") {
			t.Fatalf("scalar text dropped: %s", gotWith)
		}
	})
}

func TestPack_YAML13PacksQuietly(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.3\n---\nname: svc\nport: 80\n"})
	var buf bytes.Buffer
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Logger = NewLogger(&buf, false)
	got, err := Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if string(got) != yaml12Want {
		t.Fatalf("output =\n%q", got)
	}
	if buf.Len() != 0 {
		t.Fatalf("log = %s", buf.String())
	}
}

func TestPack_YAML12Debug(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": yaml12Doc})
	var buf bytes.Buffer
	opts := testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow)
	opts.Logger = NewLogger(&buf, true)
	if _, err := Pack(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	log := buf.String()
	if strings.Count(log, "declares %YAML 1.2") != 1 || !strings.Contains(log, "[DEBUG]") || strings.Contains(log, "[WARN]") {
		t.Fatalf("log = %s", log)
	}

	buf.Reset()
	opts.Logger = NewLogger(&buf, false)
	if _, err := Pack(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Fatalf("quiet log = %s", buf.String())
	}
}

func TestPack_YAML20Error(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 2.0\n---\nname: svc\nport: 80\n"})
	_, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModePreserve, MergeShallow))
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "svc.yml") || !strings.Contains(msg, "incompatible YAML document") {
		t.Fatalf("error = %s", msg)
	}
}

func TestPack_YAML12KeepsErrorLine(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\n---\nname: svc\nport: [\n"})
	_, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "svc.yml:5:1") {
		t.Fatalf("error = %s", err)
	}
}

func TestPack_YAML12DuplicateStillErrors(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.1\n%YAML 1.1\n---\nname: svc\n"})
	_, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
	if err == nil || !strings.Contains(err.Error(), "duplicate %YAML directive") {
		t.Fatalf("error = %v", err)
	}
}

func TestPack_YAML12AnchorIndex(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
		"app.yml":  "got: *shared\n",
	})
	_, err := Pack(context.Background(), testOpts(dir, FormatYAML, false, false, ModeCanonical, MergeShallow))
	if err == nil || !strings.Contains(err.Error(), "defined in defs.yml") {
		t.Fatalf("error = %v", err)
	}
}

func TestPack_YAML13IncludedFilePacks(t *testing.T) {
	root := createTestDir(t, map[string]string{
		"pack/svc.yml": "name: svc\nextra: !include ../piece.yml\n",
		"piece.yml":    "%YAML 1.3\n---\nport: 80\n",
	})
	opts := testOpts(filepath.Join(root, "pack"), FormatYAML, true, false, ModeCanonical, MergeShallow)
	opts.Chroot = root
	got, err := Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if !strings.Contains(string(got), "port: 80") {
		t.Fatalf("output = %s", got)
	}
}

func TestPack_IncludeDirectivePackRootFallback(t *testing.T) {
	orb := map[string]string{
		"src/jobs/build.yml":   "steps:\n  - run: <<include(scripts/build.sh)>>\n",
		"src/scripts/build.sh": "echo build\n",
	}

	t.Run("orb layout", func(t *testing.T) {
		root := createTestDir(t, orb)
		var buf bytes.Buffer
		opts := testOpts(filepath.Join(root, "src"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Logger = NewLogger(&buf, true)
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if !strings.Contains(string(got), "echo build") || strings.Contains(string(got), "<<include") {
			t.Fatalf("output = %s", got)
		}
		absPack, err := filepath.Abs(filepath.Join(root, "src"))
		if err != nil {
			t.Fatal(err)
		}
		log := buf.String()
		want := "<<include(scripts/build.sh)>> using pack root path " + filepath.Join(absPack, "scripts", "build.sh")
		if !strings.Contains(log, want) {
			t.Fatalf("log = %s", log)
		}
	})

	t.Run("quiet", func(t *testing.T) {
		root := createTestDir(t, orb)
		var buf bytes.Buffer
		opts := testOpts(filepath.Join(root, "src"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Logger = NewLogger(&buf, false)
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if !strings.Contains(string(got), "echo build") {
			t.Fatalf("output = %s", got)
		}
		if strings.Contains(buf.String(), "using pack root path") {
			t.Fatalf("log = %s", buf.String())
		}
	})

	t.Run("flag off leaves the directive", func(t *testing.T) {
		root := createTestDir(t, orb)
		var buf bytes.Buffer
		opts := testOpts(filepath.Join(root, "src"), FormatYAML, false, false, ModeCanonical, MergeShallow)
		opts.Logger = NewLogger(&buf, true)
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "include(scripts/build.sh)") || strings.Contains(out, "echo build") {
			t.Fatalf("output = %s", out)
		}
		if strings.Contains(buf.String(), "using pack root path") {
			t.Fatalf("log = %s", buf.String())
		}
	})

	t.Run("wider chroot still uses the pack directory", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"scripts/build.sh":     "from-chroot\n",
			"src/scripts/build.sh": "from-pack\n",
			"src/jobs/build.yml":   "run: <<include(scripts/build.sh)>>\n",
		})
		opts := testOpts(filepath.Join(root, "src"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Chroot = root
		got, err := Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "from-pack") || strings.Contains(out, "from-chroot") {
			t.Fatalf("output = %s", out)
		}
	})

	t.Run("file only under chroot is not used", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"scripts/build.sh":   "from-chroot\n",
			"src/jobs/build.yml": "run: <<include(scripts/build.sh)>>\n",
		})
		opts := testOpts(filepath.Join(root, "src"), FormatYAML, true, false, ModeCanonical, MergeShallow)
		opts.Chroot = root
		_, err := Pack(context.Background(), opts)
		if err == nil {
			t.Fatal("expected missing-file error")
		}
		absPack, absErr := filepath.Abs(filepath.Join(root, "src"))
		if absErr != nil {
			t.Fatal(absErr)
		}
		msg := err.Error()
		if !strings.Contains(msg, filepath.Join(absPack, "jobs", "scripts", "build.sh")) || !strings.Contains(msg, filepath.Join(absPack, "scripts", "build.sh")) {
			t.Fatalf("error = %v", err)
		}
		if strings.Contains(msg, "from-chroot") {
			t.Fatalf("error = %v", err)
		}
	})
}
