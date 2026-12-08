package include

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jksmth/fyaml/internal/logger"
	"go.yaml.in/yaml/v4"
)

func TestMaybeIncludeFile_NoInclude(t *testing.T) {
	// Regular strings without include directives should pass through unchanged
	tests := []string{
		"hello world",
		"echo 'Hello World'",
		"some: yaml: value",
		"",
		"<<notaninclude>>",
		"include(file.txt)",
	}

	chroot := "/tmp"
	for _, s := range tests {
		result, err := MaybeIncludeFile(s, "/tmp", chroot)
		if err != nil {
			t.Errorf("MaybeIncludeFile(%q) error = %v", s, err)
		}
		if result != s {
			t.Errorf("MaybeIncludeFile(%q) = %q, want %q", s, result, s)
		}
	}
}

func TestMaybeIncludeFile_ValidInclude(t *testing.T) {
	// Create a temp directory with a test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.sh")
	testContent := "#!/bin/bash\necho 'Hello World'"

	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	tests := []struct {
		input    string
		expected string
	}{
		{"<<include(test.sh)>>", testContent},
		{"<< include(test.sh) >>", testContent},
		{"<<  include(test.sh)  >>", testContent},
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	for _, tt := range tests {
		result, err := MaybeIncludeFile(tt.input, tmpDir, absTmpDir)
		if err != nil {
			t.Errorf("MaybeIncludeFile(%q) error = %v", tt.input, err)
		}
		if result != tt.expected {
			t.Errorf("MaybeIncludeFile(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestMaybeIncludeFile_SubdirectoryInclude(t *testing.T) {
	// Create a temp directory with a nested structure
	tmpDir := t.TempDir()
	scriptsDir := filepath.Join(tmpDir, "scripts")
	if err := os.Mkdir(scriptsDir, 0700); err != nil {
		t.Fatalf("Failed to create scripts directory: %v", err)
	}

	testFile := filepath.Join(scriptsDir, "hello.sh")
	testContent := "echo 'Hello from subdirectory'"

	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	result, err := MaybeIncludeFile("<<include(scripts/hello.sh)>>", tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("MaybeIncludeFile() error = %v", err)
	}
	if result != testContent {
		t.Errorf("MaybeIncludeFile() = %q, want %q", result, testContent)
	}
}

func TestMaybeIncludeFile_PreservesDoubleAngleBrackets(t *testing.T) {
	// Content with << is copied through unchanged. Included text is not
	// scanned for further directives.
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.sh")
	testContent := "echo '<<something>>'"

	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	result, err := MaybeIncludeFile("<<include(test.sh)>>", tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("MaybeIncludeFile() error = %v", err)
	}

	// Content should be returned exactly as-is, without escaping
	expected := "echo '<<something>>'"
	if result != expected {
		t.Errorf("MaybeIncludeFile() = %q, want %q", result, expected)
	}
}

func TestMaybeIncludeFile_EmbeddedAndMultiple(t *testing.T) {
	tmpDir := t.TempDir()
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}
	files := map[string]string{
		"a.txt":      "AAA",
		"b.txt":      "BBB",
		"angles.txt": "echo '<<something>>'",
		"nested.txt": "<<include(b.txt)>>",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0600); err != nil {
			t.Fatalf("Failed to write %s: %v", name, err)
		}
	}

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{name: "exact", input: "<<include(a.txt)>>", want: "AAA"},
		{name: "exact whitespace", input: "<< include(a.txt) >>", want: "AAA"},
		{name: "embedded", input: "prefix <<include(a.txt)>> suffix", want: "prefix AAA suffix"},
		{name: "embedded quotes", input: `see "<<include(a.txt)>>"`, want: `see "AAA"`},
		{name: "multiple", input: "<<include(a.txt)>> <<include(b.txt)>>", want: "AAA BBB"},
		{name: "multiple with text", input: "echo <<include(a.txt)>> && echo <<include(b.txt)>>", want: "echo AAA && echo BBB"},
		{name: "adjacent", input: "<<include(a.txt)>><<include(b.txt)>>", want: "AAABBB"},
		{name: "repeated", input: "<<include(a.txt)>> <<include(a.txt)>>", want: "AAA AAA"},
		{name: "exact does not rescan", input: "<<include(nested.txt)>>", want: "<<include(b.txt)>>"},
		{name: "embedded does not rescan", input: "x <<include(nested.txt)>> y", want: "x <<include(b.txt)>> y"},
		{name: "embedded keeps angle brackets", input: "pre <<include(angles.txt)>> post", want: "pre echo '<<something>>' post"},
		{name: "missing exact", input: "<<include(missing.txt)>>", wantErr: "could not open"},
		{name: "missing embedded", input: "see <<include(missing.txt)>>", wantErr: "could not open"},
		{name: "missing second", input: "<<include(a.txt)>> <<include(missing.txt)>>", wantErr: "could not open"},
		{name: "no directive", input: "plain text", want: "plain text"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MaybeIncludeFile(tt.input, tmpDir, absTmpDir)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("MaybeIncludeFile(%q) error = nil, want %q", tt.input, tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("MaybeIncludeFile(%q) error = %v, want %q", tt.input, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("MaybeIncludeFile(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("MaybeIncludeFile(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestWholeIncludeDirective(t *testing.T) {
	whole := []string{
		"<<include(test.sh)>>",
		"<<include(scripts/hello.sh)>>",
		"<< include(a.txt)>>",
		"<<include(../shared/defaults.yml)>>",
		"<<include(a.txt) >>",
	}
	for _, s := range whole {
		if !WholeIncludeDirective(s) {
			t.Errorf("WholeIncludeDirective(%q) = false, want true", s)
		}
	}
	notWhole := []string{
		"",
		"echo <<include(test.sh)>>",
		"<<include(test.sh)>> && exit",
		"prefix <<include(test.sh)>> suffix",
		"<<include(a.sh)>> <<include(b.sh)>>",
		"<<include()>>",
		" <<include(a.sh)>>",
		"<<include(a.sh)>> ",
		"plain",
	}
	for _, s := range notWhole {
		if WholeIncludeDirective(s) {
			t.Errorf("WholeIncludeDirective(%q) = true, want false", s)
		}
	}
}

func TestContainsIncludeDirective(t *testing.T) {
	contains := []string{
		"<<include(test.sh)>>",
		"<< include(a.txt) >>",
		"echo <<include(test.sh)>>",
		"<<include(test.sh)>> && exit",
		"prefix <<include(test.sh)>> suffix",
		"<<include(a.sh)>> <<include(b.sh)>>",
		" <<include(a.sh)>>",
		"<<include(a.sh)>> ",
	}
	for _, s := range contains {
		if !ContainsIncludeDirective(s) {
			t.Errorf("ContainsIncludeDirective(%q) = false, want true", s)
		}
	}
	absent := []string{
		"",
		"plain",
		"<<include()>>",
		"<<notaninclude>>",
		"include(file.txt)",
	}
	for _, s := range absent {
		if ContainsIncludeDirective(s) {
			t.Errorf("ContainsIncludeDirective(%q) = true, want false", s)
		}
	}
}

func TestMaybeIncludeFile_ErrorFileNotFound(t *testing.T) {
	tmpDir := t.TempDir()

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	_, err = MaybeIncludeFile("<<include(nonexistent.sh)>>", tmpDir, absTmpDir)
	if err == nil {
		t.Error("MaybeIncludeFile() expected error for missing file")
	}
	if !strings.Contains(err.Error(), "could not open") {
		t.Errorf("MaybeIncludeFile() error = %v, want 'could not open'", err)
	}
}

func TestMaybeIncludeFile_RelativePathsWithParent(t *testing.T) {
	// Test that relative paths with ../ work (sibling directory access)
	tmpDir := t.TempDir()
	baseDir := filepath.Join(tmpDir, "config", "commands")
	scriptsDir := filepath.Join(tmpDir, "config", "scripts")
	if err := os.MkdirAll(baseDir, 0700); err != nil {
		t.Fatalf("Failed to create base directory: %v", err)
	}
	if err := os.MkdirAll(scriptsDir, 0700); err != nil {
		t.Fatalf("Failed to create scripts directory: %v", err)
	}

	// Create a file in the scripts directory (sibling to commands)
	scriptFile := filepath.Join(scriptsDir, "script.sh")
	scriptContent := "echo 'relative path with ..'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to create script: %v", err)
	}

	// Include from commands to scripts (../scripts/script.sh)
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	result, err := MaybeIncludeFile("<<include(../scripts/script.sh)>>", baseDir, absTmpDir)
	if err != nil {
		t.Errorf("MaybeIncludeFile() error = %v, expected relative path to work", err)
	}
	if result != scriptContent {
		t.Errorf("MaybeIncludeFile() = %q, want %q", result, scriptContent)
	}
}

func TestInlineIncludes_ScalarNode(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "script.sh")
	testContent := "echo 'Hello'"

	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	node := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: "<<include(script.sh)>>",
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = InlineIncludes(node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("InlineIncludes() error = %v", err)
	}
	if node.Value != testContent {
		t.Errorf("InlineIncludes() node.Value = %q, want %q", node.Value, testContent)
	}
}

func TestInlineIncludes_NestedDocument(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "script.sh")
	testContent := "#!/bin/bash\necho 'Hello'"

	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	// Create a YAML document with nested structure
	yamlContent := `
description: A test command
steps:
  - run:
      name: Hello
      command: <<include(script.sh)>>
`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = InlineIncludes(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("InlineIncludes() error = %v", err)
	}

	// Marshal back and verify include was replaced
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	if !strings.Contains(string(out), "echo 'Hello'") {
		t.Errorf("InlineIncludes() output does not contain included content:\n%s", out)
	}
	if strings.Contains(string(out), "<<include") {
		t.Errorf("InlineIncludes() output still contains include directive:\n%s", out)
	}
}

func TestInlineIncludes_NilNode(t *testing.T) {
	// Should not panic on nil node
	err := InlineIncludes(nil, "/tmp", "/tmp")
	if err != nil {
		t.Errorf("InlineIncludes(nil) error = %v", err)
	}
}

func TestInlineIncludes_EmptyScalar(t *testing.T) {
	// Empty scalar values should be skipped
	node := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: "",
	}

	err := InlineIncludes(node, "/tmp", "/tmp")
	if err != nil {
		t.Errorf("InlineIncludes() error = %v", err)
	}
	if node.Value != "" {
		t.Errorf("InlineIncludes() node.Value = %q, want empty", node.Value)
	}
}

func TestInlineIncludes_PreservesNonIncludeValues(t *testing.T) {
	// Non-include scalar values should be preserved
	node := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: "echo 'Hello World'",
	}

	err := InlineIncludes(node, "/tmp", "/tmp")
	if err != nil {
		t.Errorf("InlineIncludes() error = %v", err)
	}
	if node.Value != "echo 'Hello World'" {
		t.Errorf("InlineIncludes() node.Value = %q, want 'echo 'Hello World''", node.Value)
	}
}

func TestMaybeIncludeFile_AbsolutePathWithinChroot(t *testing.T) {
	// Test that absolute paths within chroot are allowed
	tmpDir := t.TempDir()
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	scriptFile := filepath.Join(tmpDir, "script.sh")
	scriptContent := "echo 'absolute path within root'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to create script: %v", err)
	}

	absScriptFile, err := filepath.Abs(scriptFile)
	if err != nil {
		t.Fatalf("Failed to get absolute script path: %v", err)
	}

	// Use absolute path in include - should work since it's within chroot
	result, err := MaybeIncludeFile(fmt.Sprintf("<<include(%s)>>", absScriptFile), tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("MaybeIncludeFile() with absolute path within chroot error = %v", err)
	}
	if result != scriptContent {
		t.Errorf("MaybeIncludeFile() = %q, want %q", result, scriptContent)
	}
}

func TestMaybeIncludeFile_AbsolutePathOutsideChroot(t *testing.T) {
	// Test that absolute paths outside chroot are rejected
	tmpDir := t.TempDir()
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Create a file outside the chroot
	outsideDir := t.TempDir()
	scriptFile := filepath.Join(outsideDir, "script.sh")
	scriptContent := "echo 'outside chroot'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to create script: %v", err)
	}

	absScriptFile, err := filepath.Abs(scriptFile)
	if err != nil {
		t.Fatalf("Failed to get absolute script path: %v", err)
	}

	// Use absolute path outside chroot - should fail
	_, err = MaybeIncludeFile(fmt.Sprintf("<<include(%s)>>", absScriptFile), tmpDir, absTmpDir)
	if err == nil {
		t.Error("MaybeIncludeFile() expected error for absolute path outside chroot")
	}
	if !strings.Contains(err.Error(), "escapes chroot boundary") {
		t.Errorf("MaybeIncludeFile() error = %v, want 'escapes chroot boundary'", err)
	}
}

func TestMaybeIncludeFile_RelativePathEscapesChroot(t *testing.T) {
	// Test that relative paths that escape chroot are rejected
	tmpDir := t.TempDir()
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Create a file outside the chroot
	outsideDir := t.TempDir()
	scriptFile := filepath.Join(outsideDir, "script.sh")
	scriptContent := "echo 'outside chroot'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to create script: %v", err)
	}

	// Create a subdirectory in chroot
	subDir := filepath.Join(tmpDir, "subdir")
	if err := os.MkdirAll(subDir, 0700); err != nil {
		t.Fatalf("Failed to create subdir: %v", err)
	}

	// Try to include file outside using ../ - should fail
	// Calculate relative path that would escape
	relPath, err := filepath.Rel(subDir, scriptFile)
	if err != nil {
		t.Fatalf("Failed to calculate relative path: %v", err)
	}

	_, err = MaybeIncludeFile(fmt.Sprintf("<<include(%s)>>", relPath), subDir, absTmpDir)
	if err == nil {
		t.Error("MaybeIncludeFile() expected error for path escaping chroot")
	}
	if !strings.Contains(err.Error(), "escapes chroot boundary") {
		t.Errorf("MaybeIncludeFile() error = %v, want 'escapes chroot boundary'", err)
	}
}

func TestMaybeIncludeFile_OpenRootError(t *testing.T) {
	// Test error when chroot doesn't exist
	// The path validation catches this before os.OpenRoot, resulting in "escapes chroot boundary" error
	tmpDir := t.TempDir()
	nonexistentRoot := filepath.Join(tmpDir, "nonexistent")

	_, err := MaybeIncludeFile("<<include(test.sh)>>", tmpDir, nonexistentRoot)
	if err == nil {
		t.Error("MaybeIncludeFile() expected error for non-existent chroot")
	}
	// When chroot doesn't exist, filepath.Rel yields a path whose first element
	// is ".." (for example "../test.sh"). That is a real parent element, so
	// validation still reports "escapes chroot boundary" before os.OpenRoot.
	if !strings.Contains(err.Error(), "escapes chroot boundary") {
		t.Errorf("MaybeIncludeFile() error = %v, want 'escapes chroot boundary'", err)
	}
}

func TestInlineIncludes_ErrorPropagation(t *testing.T) {
	// Test that errors from MaybeIncludeFile are propagated correctly
	tmpDir := t.TempDir()
	nonexistentRoot := filepath.Join(tmpDir, "nonexistent")

	node := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: "<<include(nonexistent.sh)>>",
	}

	err := InlineIncludes(node, tmpDir, nonexistentRoot)
	if err == nil {
		t.Error("InlineIncludes() expected error for invalid include")
	}
	// Error should be propagated from MaybeIncludeFile
	// When chroot doesn't exist, this results in "escapes chroot boundary" error
	if !strings.Contains(err.Error(), "escapes chroot boundary") {
		t.Errorf("InlineIncludes() error = %v, want 'escapes chroot boundary'", err)
	}
}

// =============================================================================
// Tag-based include tests (!include and !include-text)
// =============================================================================

func TestProcessIncludeTag_YAMLFile(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a YAML file to include
	includeFile := filepath.Join(tmpDir, "defaults.yml")
	includeContent := "timeout: 30\nretries: 3"
	if err := os.WriteFile(includeFile, []byte(includeContent), 0600); err != nil {
		t.Fatalf("Failed to write include file: %v", err)
	}

	// Create a YAML document with !include tag
	yamlContent := `name: api
config: !include defaults.yml`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTag() error = %v", err)
	}

	// Marshal back and verify include was replaced
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	if !strings.Contains(string(out), "timeout: 30") {
		t.Errorf("ProcessIncludeTag() output does not contain included content:\n%s", out)
	}
	if !strings.Contains(string(out), "retries: 3") {
		t.Errorf("ProcessIncludeTag() output does not contain included content:\n%s", out)
	}
	if strings.Contains(string(out), "!include") {
		t.Errorf("ProcessIncludeTag() output still contains !include tag:\n%s", out)
	}
}

func TestProcessIncludeTag_NestedYAML(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a YAML file with nested structure
	includeFile := filepath.Join(tmpDir, "defaults.yml")
	includeContent := `settings:
  timeout: 30
  retries: 3`
	if err := os.WriteFile(includeFile, []byte(includeContent), 0600); err != nil {
		t.Fatalf("Failed to write include file: %v", err)
	}

	// Create a YAML document with !include tag
	yamlContent := `name: api
config: !include defaults.yml`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTag() error = %v", err)
	}

	// Marshal back and verify structure
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	if !strings.Contains(string(out), "settings:") {
		t.Errorf("ProcessIncludeTag() output does not contain nested structure:\n%s", out)
	}
}

func TestProcessIncludeTextTag_TextFile(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a text file to include
	scriptFile := filepath.Join(tmpDir, "script.sh")
	scriptContent := "#!/bin/bash\necho 'Hello World'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to write script file: %v", err)
	}

	// Create a YAML document with !include-text tag
	yamlContent := `name: deploy
command: !include-text script.sh`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTextTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTextTag() error = %v", err)
	}

	// Marshal back and verify include was replaced with text
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	if !strings.Contains(string(out), "echo 'Hello World'") {
		t.Errorf("ProcessIncludeTextTag() output does not contain script content:\n%s", out)
	}
	if strings.Contains(string(out), "!include-text") {
		t.Errorf("ProcessIncludeTextTag() output still contains !include-text tag:\n%s", out)
	}
}

func TestProcessIncludeTextTag_EquivalentToDirective(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a text file
	scriptFile := filepath.Join(tmpDir, "script.sh")
	scriptContent := "echo 'test content'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to write script file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Test with !include-text tag
	yamlContentTag := `command: !include-text script.sh`
	var nodeTag yaml.Node
	if err := yaml.Load([]byte(yamlContentTag), &nodeTag); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}
	err = ProcessIncludeTextTag(&nodeTag, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTextTag() error = %v", err)
	}

	// Test with <<include()>> directive
	yamlContentDirective := `command: <<include(script.sh)>>`
	var nodeDirective yaml.Node
	if err := yaml.Load([]byte(yamlContentDirective), &nodeDirective); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}
	err = InlineIncludes(&nodeDirective, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("InlineIncludes() error = %v", err)
	}

	// Both should produce equivalent content when decoded
	var resultTag, resultDirective interface{}
	if err := nodeTag.Load(&resultTag); err != nil {
		t.Fatalf("Failed to decode tag result: %v", err)
	}
	if err := nodeDirective.Load(&resultDirective); err != nil {
		t.Fatalf("Failed to decode directive result: %v", err)
	}

	// Compare the decoded values
	tagMap := resultTag.(map[string]interface{})
	directiveMap := resultDirective.(map[string]interface{})

	if tagMap["command"] != directiveMap["command"] {
		t.Errorf("!include-text and <<include()>> produced different content:\nTag: %v\nDirective: %v",
			tagMap["command"], directiveMap["command"])
	}
}

func TestProcessIncludes_CombinedUsage(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a YAML file for !include
	yamlFile := filepath.Join(tmpDir, "metadata.yml")
	yamlContent := "version: 1.0\nauthor: test"
	if err := os.WriteFile(yamlFile, []byte(yamlContent), 0600); err != nil {
		t.Fatalf("Failed to write YAML file: %v", err)
	}

	// Create a text file for !include-text
	scriptFile := filepath.Join(tmpDir, "script.sh")
	scriptContent := "echo 'deploy'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to write script file: %v", err)
	}

	// Create a text file for <<include()>>
	validateFile := filepath.Join(tmpDir, "validate.sh")
	validateContent := "echo 'validate'"
	if err := os.WriteFile(validateFile, []byte(validateContent), 0600); err != nil {
		t.Fatalf("Failed to write validate file: %v", err)
	}

	// Create a YAML document with all three include mechanisms
	mainContent := `name: deploy
metadata: !include metadata.yml
steps:
  - deploy: !include-text script.sh
  - validate: <<include(validate.sh)>>`

	var node yaml.Node
	if err := yaml.Load([]byte(mainContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Process all includes
	err = ProcessIncludes(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludes() error = %v", err)
	}

	// Marshal and verify all includes were processed
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	outStr := string(out)
	if !strings.Contains(outStr, "version: 1.0") {
		t.Errorf("ProcessIncludes() did not process !include:\n%s", outStr)
	}
	if !strings.Contains(outStr, "echo 'deploy'") {
		t.Errorf("ProcessIncludes() did not process !include-text:\n%s", outStr)
	}
	if !strings.Contains(outStr, "echo 'validate'") {
		t.Errorf("ProcessIncludes() did not process <<include()>>:\n%s", outStr)
	}
	if strings.Contains(outStr, "!include") || strings.Contains(outStr, "<<include") {
		t.Errorf("ProcessIncludes() output still contains include markers:\n%s", outStr)
	}
}

func TestProcessIncludes_NilNode(t *testing.T) {
	err := ProcessIncludes(nil, "/tmp", "/tmp")
	if err != nil {
		t.Errorf("ProcessIncludes(nil) error = %v", err)
	}
}

func TestProcessIncludeTag_ErrorInvalidNodeType(t *testing.T) {
	// !include tag on non-scalar should error
	yamlContent := `config: !include
  - item1
  - item2`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	err := ProcessIncludeTag(&node, "/tmp", "/tmp")
	if err == nil {
		t.Error("ProcessIncludeTag() expected error for non-scalar node")
	}
	if !strings.Contains(err.Error(), "must be used on a scalar value") {
		t.Errorf("ProcessIncludeTag() error = %v, want 'must be used on a scalar value'", err)
	}
}

func TestProcessIncludeTextTag_ErrorInvalidNodeType(t *testing.T) {
	// !include-text tag on non-scalar should error
	yamlContent := `config: !include-text
  - item1
  - item2`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	err := ProcessIncludeTextTag(&node, "/tmp", "/tmp")
	if err == nil {
		t.Error("ProcessIncludeTextTag() expected error for non-scalar node")
	}
	if !strings.Contains(err.Error(), "must be used on a scalar value") {
		t.Errorf("ProcessIncludeTextTag() error = %v, want 'must be used on a scalar value'", err)
	}
}

func TestProcessIncludeTag_PathEscaping(t *testing.T) {
	tmpDir := t.TempDir()
	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Create a file outside chroot
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.yml")
	if err := os.WriteFile(outsideFile, []byte("secret: data"), 0600); err != nil {
		t.Fatalf("Failed to write file: %v", err)
	}

	// Try to include file outside chroot
	relPath, _ := filepath.Rel(tmpDir, outsideFile)
	yamlContent := fmt.Sprintf(`config: !include %s`, relPath)

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err == nil {
		t.Error("ProcessIncludeTag() expected error for path escaping")
	}
	if !strings.Contains(err.Error(), "escapes chroot boundary") {
		t.Errorf("ProcessIncludeTag() error = %v, want 'escapes chroot boundary'", err)
	}
}

func TestLoadFileText_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testContent := "hello world"
	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	result, err := LoadFileText("test.txt", tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("LoadFileText() error = %v", err)
	}
	if result != testContent {
		t.Errorf("LoadFileText() = %q, want %q", result, testContent)
	}
}

func TestLoadFileFragment_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.yml")
	testContent := "key: value"
	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	fragment, err := LoadFileFragment("test.yml", tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("LoadFileFragment() error = %v", err)
	}
	if fragment == nil {
		t.Error("LoadFileFragment() returned nil fragment")
	}
}

func TestLoadFileFragment_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "invalid.yml")
	// Invalid YAML - unclosed bracket
	testContent := "key: [unclosed"
	if err := os.WriteFile(testFile, []byte(testContent), 0600); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	_, err = LoadFileFragment("invalid.yml", tmpDir, absTmpDir)
	if err == nil {
		t.Error("LoadFileFragment() expected error for invalid YAML")
	}
	if !strings.Contains(err.Error(), "failed to parse YAML/JSON") {
		t.Errorf("LoadFileFragment() error = %v, want 'failed to parse YAML/JSON'", err)
	}
}

func TestNestedIncludes(t *testing.T) {
	tmpDir := t.TempDir()

	// Create nested include files
	level2File := filepath.Join(tmpDir, "level2.yml")
	if err := os.WriteFile(level2File, []byte("deep: value"), 0600); err != nil {
		t.Fatalf("Failed to write level2 file: %v", err)
	}

	level1File := filepath.Join(tmpDir, "level1.yml")
	level1Content := `nested: !include level2.yml`
	if err := os.WriteFile(level1File, []byte(level1Content), 0600); err != nil {
		t.Fatalf("Failed to write level1 file: %v", err)
	}

	// Main file includes level1
	mainContent := `root: !include level1.yml`
	var node yaml.Node
	if err := yaml.Load([]byte(mainContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTag() error = %v", err)
	}

	// Marshal and verify nested includes were processed
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	if !strings.Contains(string(out), "deep: value") {
		t.Errorf("Nested includes not fully processed:\n%s", out)
	}
}

func TestProcessIncludeTag_JSONFile(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a JSON file to include
	jsonFile := filepath.Join(tmpDir, "defaults.json")
	jsonContent := `{"timeout": 30, "retries": 3}`
	if err := os.WriteFile(jsonFile, []byte(jsonContent), 0600); err != nil {
		t.Fatalf("Failed to write JSON file: %v", err)
	}

	// Create a YAML file that includes the JSON file
	yamlContent := `name: api
config: !include defaults.json`

	var node yaml.Node
	if err := yaml.Load([]byte(yamlContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTag() error = %v", err)
	}

	// Decode and verify JSON was parsed and included
	var result map[string]interface{}
	if err := node.Load(&result); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	config, ok := result["config"].(map[string]interface{})
	if !ok {
		t.Fatalf("config is not a map, got %T: %v", result["config"], result["config"])
	}

	// JSON numbers may be parsed as int or float64 depending on the library
	timeout := config["timeout"]
	if timeout != 30 && timeout != float64(30) {
		t.Errorf("ProcessIncludeTag() did not include JSON content. Got timeout: %v (type: %T)", timeout, timeout)
	}
	retries := config["retries"]
	if retries != 3 && retries != float64(3) {
		t.Errorf("ProcessIncludeTag() did not include JSON content. Got retries: %v (type: %T)", retries, retries)
	}
}

func TestProcessIncludes_JSONFileWithDirective(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a script file
	scriptFile := filepath.Join(tmpDir, "script.sh")
	scriptContent := "echo 'test'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to write script file: %v", err)
	}

	// Create a JSON file with <<include()>> directive
	jsonContent := `{
  "name": "api",
  "command": "<<include(script.sh)>>"
}`

	var node yaml.Node
	if err := yaml.Load([]byte(jsonContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Process includes
	err = ProcessIncludes(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludes() error = %v", err)
	}

	// Decode and verify
	var result map[string]interface{}
	if err := node.Load(&result); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	if result["command"] != scriptContent {
		t.Errorf("ProcessIncludes() did not process <<include()>> in JSON. Got: %v", result["command"])
	}
}

func TestProcessIncludeTag_JSONFileWithTag(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a JSON file to include
	jsonFile := filepath.Join(tmpDir, "defaults.json")
	jsonContent := `{"timeout": 30, "retries": 3}`
	if err := os.WriteFile(jsonFile, []byte(jsonContent), 0600); err != nil {
		t.Fatalf("Failed to write JSON file: %v", err)
	}

	// Create a JSON file with !include tag (non-standard JSON, but supported)
	mainContent := `{
  "name": "api",
  "config": !include defaults.json
}`

	var node yaml.Node
	if err := yaml.Load([]byte(mainContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal JSON with tag: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	err = ProcessIncludeTag(&node, tmpDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludeTag() error = %v", err)
	}

	// Decode and verify
	var result map[string]interface{}
	if err := node.Load(&result); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	config, ok := result["config"].(map[string]interface{})
	if !ok {
		t.Fatalf("config is not a map, got %T", result["config"])
	}

	if config["timeout"] != 30 {
		t.Errorf("ProcessIncludeTag() did not include JSON content. Got timeout: %v", config["timeout"])
	}
	if config["retries"] != 3 {
		t.Errorf("ProcessIncludeTag() did not include JSON content. Got retries: %v", config["retries"])
	}
}

func TestProcessIncludeTag_RelativePathInIncludedFile(t *testing.T) {
	// Test that includes within an included file are resolved relative to
	// the included file's directory, not the original file's directory.
	// This matches the scenario: definitions/@steps.yml includes step-templates/security-scan.yml,
	// and security-scan.yml includes ../../scripts/security-scan.sh
	tmpDir := t.TempDir()

	// Create scripts directory at root level
	scriptsDir := filepath.Join(tmpDir, "scripts")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatalf("Failed to create scripts directory: %v", err)
	}
	scriptFile := filepath.Join(scriptsDir, "test.sh")
	scriptContent := "#!/bin/bash\necho 'test script'"
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0600); err != nil {
		t.Fatalf("Failed to write script file: %v", err)
	}

	// Create definitions/step-templates/ directory structure
	definitionsDir := filepath.Join(tmpDir, "definitions")
	stepTemplatesDir := filepath.Join(definitionsDir, "step-templates")
	if err := os.MkdirAll(stepTemplatesDir, 0755); err != nil {
		t.Fatalf("Failed to create step-templates directory: %v", err)
	}
	stepFile := filepath.Join(stepTemplatesDir, "test-step.yml")
	// The step file includes a script using a relative path that should be resolved
	// relative to definitions/step-templates/, not definitions/
	// From definitions/step-templates/, going up two directories (../../) gets to tmpDir root,
	// then scripts/test.sh is at tmpDir/scripts/test.sh
	stepContent := `name: Test Step
script:
  - !include-text ../../scripts/test.sh`
	if err := os.WriteFile(stepFile, []byte(stepContent), 0600); err != nil {
		t.Fatalf("Failed to write step file: %v", err)
	}

	// Create a main file in definitions/ that includes the step file
	mainFile := filepath.Join(definitionsDir, "main.yml")
	mainContent := `steps:
  - step: !include step-templates/test-step.yml`
	if err := os.WriteFile(mainFile, []byte(mainContent), 0600); err != nil {
		t.Fatalf("Failed to write main file: %v", err)
	}

	// Parse and process includes
	var node yaml.Node
	if err := yaml.Load([]byte(mainContent), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v", err)
	}

	absTmpDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}

	// Process includes starting from definitions/ directory
	err = ProcessIncludes(&node, definitionsDir, absTmpDir)
	if err != nil {
		t.Errorf("ProcessIncludes() error = %v", err)
	}

	// Marshal and verify the script content was included
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}

	outStr := string(out)
	if !strings.Contains(outStr, "test script") {
		t.Errorf("Script content not included. Output:\n%s", outStr)
	}
	if strings.Contains(outStr, "!include-text") {
		t.Errorf("Include tag not processed. Output:\n%s", outStr)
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

func TestIncludeCycleDetection(t *testing.T) {
	// Loops are reported with the chain relative to the pack directory.
	// A file included twice without a loop still expands.
	tests := []struct {
		name      string
		files     map[string]string
		start     string
		wantErr   string
		wantText  string
		wantCount int
	}{
		{
			name: "self",
			files: map[string]string{
				"self.yml": "a: !include self.yml\n",
			},
			start:   "self.yml",
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "dot-self",
			files: map[string]string{
				"self.yml": "a: !include ./self.yml\n",
			},
			start:   "self.yml",
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "parent-self",
			files: map[string]string{
				"self.yml": "a: !include sub/../self.yml\n",
			},
			start:   "self.yml",
			wantErr: "include cycle detected: self.yml -> self.yml",
		},
		{
			name: "mutual",
			files: map[string]string{
				"a.yml": "a: !include b.yml\n",
				"b.yml": "b: !include a.yml\n",
			},
			start:   "a.yml",
			wantErr: "include cycle detected: a.yml -> b.yml -> a.yml",
		},
		{
			name: "three-file",
			files: map[string]string{
				"a.yml":     "x: !include sub/b.yml\n",
				"sub/b.yml": "y: !include c.yml\n",
				"sub/c.yml": "z: !include ../a.yml\n",
			},
			start:   "a.yml",
			wantErr: "include cycle detected: a.yml -> sub/b.yml -> sub/c.yml -> a.yml",
		},
		{
			name: "diamond",
			files: map[string]string{
				"a.yml": "b: !include b.yml\nc: !include c.yml\n",
				"b.yml": "d: !include d.yml\n",
				"c.yml": "d: !include d.yml\n",
				"d.yml": "value: shared\n",
			},
			start:     "a.yml",
			wantText:  "value: shared",
			wantCount: 2,
		},
		{
			name: "repeated",
			files: map[string]string{
				"a.yml":      "one: !include shared.yml\ntwo: !include shared.yml\n",
				"shared.yml": "value: once\n",
			},
			start:     "a.yml",
			wantText:  "value: once",
			wantCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			for rel, content := range tt.files {
				path := filepath.Join(tmpDir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatalf("Failed to create directory: %v", err)
				}
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatalf("Failed to write %s: %v", rel, err)
				}
			}

			startPath := filepath.Join(tmpDir, filepath.FromSlash(tt.start))
			data, err := os.ReadFile(startPath)
			if err != nil {
				t.Fatalf("Failed to read %s: %v", tt.start, err)
			}
			var node yaml.Node
			if err := yaml.Load(data, &node); err != nil {
				t.Fatalf("Failed to unmarshal YAML: %v", err)
			}
			absDir, err := filepath.Abs(tmpDir)
			if err != nil {
				t.Fatalf("Failed to get absolute path: %v", err)
			}

			err = callWithin(t, 2*time.Second, func() error {
				return ProcessIncludesInFile(&node, startPath, filepath.Dir(startPath), absDir, absDir)
			})
			if tt.wantErr != "" {
				if err == nil {
					t.Fatal("expected include cycle error, got nil")
				}
				if err.Error() != tt.wantErr {
					t.Fatalf("error = %q, want %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}

			out, err := yaml.Dump(&node)
			if err != nil {
				t.Fatalf("Failed to marshal YAML: %v", err)
			}
			outStr := string(out)
			if strings.Contains(outStr, "!include") {
				t.Fatalf("includes were not expanded:\n%s", outStr)
			}
			if got := strings.Count(outStr, tt.wantText); got < tt.wantCount {
				t.Fatalf("output has %d occurrences of %q, want at least %d:\n%s", got, tt.wantText, tt.wantCount, outStr)
			}
		})
	}
}

// writeDotDotPack builds a pack directory containing names that start with ".."
// but are not parent-directory elements, plus a subdirectory for relative includes.
func writeDotDotPack(t *testing.T) (pack, sub, absPack string) {
	t.Helper()

	pack = t.TempDir()
	var err error
	absPack, err = filepath.Abs(pack)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}
	sub = filepath.Join(pack, "sub")
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatalf("Failed to create subdir: %v", err)
	}

	files := map[string]string{
		"..hidden.yml":                       "ok: 1\n",
		"..secret.yml":                       "secret: 1\n",
		"...yml":                             "dots: 3\n",
		"..other.yml":                        "other: 1\n",
		"..yml":                              "short: 1\n",
		"inside.yml":                         "inside: 1\n",
		filepath.Join("sub", "..secret.yml"): "nested: 1\n",
	}
	for name, body := range files {
		path := filepath.Join(pack, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatalf("Failed to write %s: %v", path, err)
		}
	}
	return pack, sub, absPack
}

func TestRelPathEscapesChroot(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		rel  string
		want bool
	}{
		{rel: "inside.yml", want: false},
		{rel: "..hidden.yml", want: false},
		{rel: "..secret.yml", want: false},
		{rel: "...yml", want: false},
		{rel: "..other.yml", want: false},
		{rel: "..yml", want: false},
		{rel: ".", want: false},
		{rel: "sub" + sep + "..secret.yml", want: false},
		{rel: "..", want: true},
		{rel: ".." + sep + "outside.yml", want: true},
		{rel: ".." + sep + ".." + sep + "outside.yml", want: true},
		{rel: ".." + sep + "..secret.yml", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			if got := relPathEscapesChroot(tt.rel); got != tt.want {
				t.Errorf("relPathEscapesChroot(%q) = %v, want %v", tt.rel, got, tt.want)
			}
		})
	}
}

func TestResolvePath_DotDotPathElement(t *testing.T) {
	pack, sub, absPack := writeDotDotPack(t)
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "outside.yml")
	if err := os.WriteFile(outsideFile, []byte("nope: 1\n"), 0600); err != nil {
		t.Fatalf("Failed to write outside file: %v", err)
	}

	tests := []struct {
		name    string
		path    string
		baseDir string
		wantRel string // empty when the path must be rejected
	}{
		{name: "hidden at root", path: "..hidden.yml", baseDir: pack, wantRel: "..hidden.yml"},
		{name: "secret from subdirectory", path: "..secret.yml", baseDir: sub, wantRel: filepath.Join("sub", "..secret.yml")},
		{name: "parent then dotted name stays inside", path: "../..secret.yml", baseDir: sub, wantRel: "..secret.yml"},
		{name: "three dots", path: "...yml", baseDir: pack, wantRel: "...yml"},
		{name: "dotdot followed by other name", path: "..other.yml", baseDir: pack, wantRel: "..other.yml"},
		{name: "dotdot followed by extension", path: "..yml", baseDir: pack, wantRel: "..yml"},
		{name: "later element is a dotted name", path: "sub/..secret.yml", baseDir: pack, wantRel: filepath.Join("sub", "..secret.yml")},
		{name: "collapse parent stays inside", path: "sub/../inside.yml", baseDir: pack, wantRel: "inside.yml"},
		{name: "parent outside", path: "../outside.yml", baseDir: pack},
		{name: "two parents outside", path: "../../outside.yml", baseDir: pack},
		{name: "collapse then parent outside", path: "sub/../../outside.yml", baseDir: pack},
		{name: "absolute outside hostname", path: "/etc/hostname", baseDir: pack},
		{name: "absolute outside file", path: outsideFile, baseDir: pack},
		{name: "dotdot alone", path: "..", baseDir: pack},
		{name: "dotdot alone from subdirectory", path: "../..", baseDir: sub},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, rel, err := resolvePath(tt.path, tt.baseDir, absPack)
			if tt.wantRel == "" {
				if err == nil {
					t.Fatalf("resolvePath(%q) succeeded with rel %q, want escapes chroot boundary", tt.path, rel)
				}
				if !strings.Contains(err.Error(), "escapes chroot boundary") {
					t.Fatalf("resolvePath(%q) error = %v, want 'escapes chroot boundary'", tt.path, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolvePath(%q) error = %v", tt.path, err)
			}
			if rel != tt.wantRel {
				t.Errorf("resolvePath(%q) rel = %q, want %q", tt.path, rel, tt.wantRel)
			}
		})
	}
}

func TestInclude_DotDotNamesAreNotEscapes(t *testing.T) {
	pack, sub, absPack := writeDotDotPack(t)

	tests := []struct {
		name    string
		path    string
		baseDir string
		want    string // substring of the expanded document; empty when rejected
	}{
		{name: "hidden at root", path: "..hidden.yml", baseDir: pack, want: "ok: 1"},
		{name: "secret from subdirectory", path: "..secret.yml", baseDir: sub, want: "nested: 1"},
		{name: "parent then dotted name stays inside", path: "../..secret.yml", baseDir: sub, want: "secret: 1"},
		{name: "three dots", path: "...yml", baseDir: pack, want: "dots: 3"},
		{name: "dotdot followed by other name", path: "..other.yml", baseDir: pack, want: "other: 1"},
		{name: "dotdot followed by extension", path: "..yml", baseDir: pack, want: "short: 1"},
		{name: "later element is a dotted name", path: "sub/..secret.yml", baseDir: pack, want: "nested: 1"},
		{name: "collapse parent stays inside", path: "sub/../inside.yml", baseDir: pack, want: "inside: 1"},
		{name: "parent outside", path: "../outside.yml", baseDir: pack},
		{name: "two parents outside", path: "../../outside.yml", baseDir: pack},
		{name: "absolute outside hostname", path: "/etc/hostname", baseDir: pack},
		{name: "dotdot alone", path: "..", baseDir: pack},
	}

	mechanisms := []string{"include", "include-text", "directive"}
	for _, mechanism := range mechanisms {
		for _, tt := range tests {
			t.Run(mechanism+"/"+tt.name, func(t *testing.T) {
				out, err := includeByMechanism(t, mechanism, tt.path, tt.baseDir, absPack)
				if tt.want == "" {
					if err == nil {
						t.Fatalf("%s %q succeeded:\n%s", mechanism, tt.path, out)
					}
					if !strings.Contains(err.Error(), "escapes chroot boundary") {
						t.Fatalf("%s %q error = %v, want 'escapes chroot boundary'", mechanism, tt.path, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s %q error = %v", mechanism, tt.path, err)
				}
				if !strings.Contains(out, tt.want) {
					t.Fatalf("%s %q output = %q, want substring %q", mechanism, tt.path, out, tt.want)
				}
			})
		}
	}
}

// includeByMechanism expands path with one of the three include mechanisms.
func includeByMechanism(t *testing.T, mechanism, path, baseDir, chroot string) (string, error) {
	t.Helper()

	var content string
	switch mechanism {
	case "include":
		content = "a: !include " + yamlSingleQuote(path) + "\n"
	case "include-text":
		content = "a: !include-text " + yamlSingleQuote(path) + "\n"
	case "directive":
		content = "a: <<include(" + path + ")>>\n"
	default:
		t.Fatalf("unknown include mechanism %q", mechanism)
	}

	var node yaml.Node
	if err := yaml.Load([]byte(content), &node); err != nil {
		t.Fatalf("Failed to unmarshal YAML: %v\n%s", err, content)
	}

	var err error
	switch mechanism {
	case "include":
		err = ProcessIncludeTag(&node, baseDir, chroot)
	case "include-text":
		err = ProcessIncludeTextTag(&node, baseDir, chroot)
	case "directive":
		err = InlineIncludes(&node, baseDir, chroot)
	}
	if err != nil {
		return "", err
	}

	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatalf("Failed to marshal YAML: %v", err)
	}
	return string(out), nil
}

func yamlSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// fixedAnchors resolves aliases from anchors defined in the fragment and from
// a caller-supplied table. It stands in for fyaml's anchor plugin in this package.
type fixedAnchors struct {
	anchors map[string]*yaml.Node
}

func (p *fixedAnchors) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return &fixedAnchorCtx{anchors: p.anchors, cur: map[string]*yaml.Node{}}, nil
}

type fixedAnchorCtx struct {
	anchors map[string]*yaml.Node
	cur     map[string]*yaml.Node
}

func (c *fixedAnchorCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *fixedAnchorCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *fixedAnchorCtx) EndDocument() error { return nil }

func (c *fixedAnchorCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	n, ok := c.anchors[name]
	return n, ok, nil
}

func sharedTimeoutNode() *yaml.Node {
	return &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "timeout"},
			{Kind: yaml.ScalarNode, Tag: "!!int", Value: "30"},
		},
	}
}

func writeIncludeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("Failed to write %s: %v", name, err)
	}
}

func TestLoadFileFragment_UnsupportedYAMLVersion(t *testing.T) {
	tmpDir := t.TempDir()
	absDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	writeIncludeFile(t, tmpDir, "piece.yml", "%YAML 2.0\n---\nport: 80\n")
	_, err = loadFileFragment("piece.yml", tmpDir, absDir, nil)
	if err == nil || !strings.Contains(err.Error(), "piece.yml") || !strings.Contains(err.Error(), "incompatible YAML document") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadFileFragment_ChrootNotDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	chrootFile := filepath.Join(tmpDir, "not-a-dir")
	if err := os.WriteFile(chrootFile, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := loadFileFragment("child.yml", chrootFile, chrootFile, nil)
	if err == nil || !strings.Contains(err.Error(), "could not open chroot") {
		t.Fatalf("error = %v", err)
	}
}

func TestDocumentContent(t *testing.T) {
	null := documentContent(nil)
	if null.Kind != yaml.ScalarNode || null.Tag != "!!null" {
		t.Fatalf("nil document = kind %v tag %q, want null scalar", null.Kind, null.Tag)
	}
	empty := documentContent(&yaml.Node{})
	if empty.Kind != yaml.ScalarNode || empty.Tag != "!!null" {
		t.Fatalf("empty document = kind %v tag %q, want null scalar", empty.Kind, empty.Tag)
	}
	inner := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if got := documentContent(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{inner}}); got != inner {
		t.Fatalf("documentContent() = %#v, want the content node", got)
	}
}

func TestLoadFileFragment_WithOptions(t *testing.T) {
	tmpDir := t.TempDir()
	absDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}
	opts := []yaml.Option{yaml.WithIndent(2)}
	plugin := &fixedAnchors{anchors: map[string]*yaml.Node{"shared": sharedTimeoutNode()}}

	t.Run("alias from caller table", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "piece.yml", "local: &local\n  n: 1\ncross: *shared\nalso: *local\n")
		fragment, err := loadFileFragment("piece.yml", tmpDir, absDir, []yaml.Option{yaml.WithPlugin(plugin)})
		if err != nil {
			t.Fatalf("loadFileFragment() error = %v", err)
		}
		var decoded map[string]any
		if err := fragment.Load(&decoded); err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		cross, ok := decoded["cross"].(map[string]any)
		if !ok {
			t.Fatalf("cross = %#v, want a map", decoded["cross"])
		}
		if cross["timeout"] != 30 {
			t.Errorf("cross.timeout = %v, want 30", cross["timeout"])
		}
		also, ok := decoded["also"].(map[string]any)
		if !ok || also["n"] != 1 {
			t.Errorf("also = %#v, want local anchor n: 1", decoded["also"])
		}
	})

	t.Run("plain document", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "plain.yml", "key: value\n")
		fragment, err := loadFileFragment("plain.yml", tmpDir, absDir, opts)
		if err != nil {
			t.Fatalf("loadFileFragment() error = %v", err)
		}
		if fragment == nil || fragment.Kind != yaml.MappingNode {
			t.Fatalf("fragment = %#v, want a mapping", fragment)
		}
	})

	t.Run("explicit null document", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "null.yml", "---\n")
		fragment, err := loadFileFragment("null.yml", tmpDir, absDir, opts)
		if err != nil {
			t.Fatalf("loadFileFragment() error = %v", err)
		}
		if fragment.Kind != yaml.ScalarNode || fragment.Tag != "!!null" {
			t.Fatalf("fragment = kind %v tag %q, want null scalar", fragment.Kind, fragment.Tag)
		}
	})

	t.Run("invalid yaml", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "bad.yml", "key: [unclosed\n")
		_, err := loadFileFragment("bad.yml", tmpDir, absDir, opts)
		if err == nil || !strings.Contains(err.Error(), "failed to parse YAML/JSON in bad.yml") {
			t.Fatalf("error = %v, want parse failure for bad.yml", err)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "empty.yml", "")
		_, err := loadFileFragment("empty.yml", tmpDir, absDir, opts)
		if err == nil || !strings.Contains(err.Error(), "failed to parse YAML/JSON in empty.yml") {
			t.Fatalf("error = %v, want parse failure for empty.yml", err)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := loadFileFragment("missing.yml", tmpDir, absDir, opts)
		if err == nil || !strings.Contains(err.Error(), "could not open missing.yml for inclusion") {
			t.Fatalf("error = %v, want could not open missing.yml", err)
		}
	})

	t.Run("chroot escape", func(t *testing.T) {
		_, err := loadFileFragment("../outside.yml", tmpDir, absDir, opts)
		if err == nil || !strings.Contains(err.Error(), "escapes chroot boundary") {
			t.Fatalf("error = %v, want escapes chroot boundary", err)
		}
	})

	t.Run("dotted name is inside chroot", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "..hidden.yml", "ok: 1\n")
		fragment, err := loadFileFragment("..hidden.yml", tmpDir, absDir, opts)
		if err != nil {
			t.Fatalf("loadFileFragment(..hidden.yml) error = %v", err)
		}
		var decoded map[string]any
		if err := fragment.Load(&decoded); err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if decoded["ok"] != 1 {
			t.Errorf("ok = %v, want 1", decoded["ok"])
		}
	})
}

func TestProcessIncludesInFileWithOptions_AliasCycleAndChroot(t *testing.T) {
	tmpDir := t.TempDir()
	absDir, err := filepath.Abs(tmpDir)
	if err != nil {
		t.Fatalf("Failed to get absolute path: %v", err)
	}
	plugin := yaml.WithPlugin(&fixedAnchors{anchors: map[string]*yaml.Node{"shared": sharedTimeoutNode()}})

	t.Run("nested include resolves alias", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "piece.yml", "piece:\n  value: *shared\n")
		writeIncludeFile(t, tmpDir, "outer.yml", "outer: !include piece.yml\n")
		writeIncludeFile(t, tmpDir, "app.yml", "app: !include outer.yml\n")

		data, err := os.ReadFile(filepath.Join(tmpDir, "app.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var node yaml.Node
		if err := yaml.Load(data, &node); err != nil {
			t.Fatal(err)
		}
		// Empty relBase uses chroot for cycle paths.
		if err := ProcessIncludesInFileWithOptions(&node, filepath.Join(tmpDir, "app.yml"), tmpDir, absDir, "", nil, plugin); err != nil {
			t.Fatalf("ProcessIncludesInFileWithOptions() error = %v", err)
		}
		var decoded map[string]any
		if err := node.Load(&decoded); err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		app, ok := decoded["app"].(map[string]any)
		if !ok {
			t.Fatalf("app = %#v", decoded["app"])
		}
		outer, ok := app["outer"].(map[string]any)
		if !ok {
			t.Fatalf("outer = %#v", app["outer"])
		}
		piece, ok := outer["piece"].(map[string]any)
		if !ok {
			t.Fatalf("piece = %#v", outer["piece"])
		}
		value, ok := piece["value"].(map[string]any)
		if !ok || value["timeout"] != 30 {
			t.Fatalf("value = %#v, want timeout 30", piece["value"])
		}
	})

	t.Run("without options alias stays unresolved", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "alone.yml", "value: *shared\n")
		writeIncludeFile(t, tmpDir, "main.yml", "main: !include alone.yml\n")
		data, err := os.ReadFile(filepath.Join(tmpDir, "main.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var node yaml.Node
		if err := yaml.Load(data, &node); err != nil {
			t.Fatal(err)
		}
		err = ProcessIncludesInFile(&node, filepath.Join(tmpDir, "main.yml"), tmpDir, absDir, absDir)
		if err == nil || !strings.Contains(err.Error(), "unknown anchor 'shared'") {
			t.Fatalf("error = %v, want unknown anchor 'shared'", err)
		}
		if !strings.Contains(err.Error(), "alone.yml") {
			t.Fatalf("error = %v, want the included path", err)
		}
	})

	t.Run("cycle still reported", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "a.yml", "a: !include b.yml\n")
		writeIncludeFile(t, tmpDir, "b.yml", "b: !include a.yml\n")
		data, err := os.ReadFile(filepath.Join(tmpDir, "a.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var node yaml.Node
		if err := yaml.Load(data, &node); err != nil {
			t.Fatal(err)
		}
		err = callWithin(t, 2*time.Second, func() error {
			return ProcessIncludesInFileWithOptions(&node, filepath.Join(tmpDir, "a.yml"), tmpDir, absDir, absDir, nil, plugin)
		})
		const want = "include cycle detected: a.yml -> b.yml -> a.yml"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
	})

	t.Run("chroot escape still rejected", func(t *testing.T) {
		writeIncludeFile(t, tmpDir, "escape.yml", "a: !include ../outside.yml\n")
		data, err := os.ReadFile(filepath.Join(tmpDir, "escape.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var node yaml.Node
		if err := yaml.Load(data, &node); err != nil {
			t.Fatal(err)
		}
		err = ProcessIncludesInFileWithOptions(&node, filepath.Join(tmpDir, "escape.yml"), tmpDir, absDir, absDir, nil, plugin)
		if err == nil || !strings.Contains(err.Error(), "escapes chroot boundary") {
			t.Fatalf("error = %v, want escapes chroot boundary", err)
		}
	})

	t.Run("nil node", func(t *testing.T) {
		if err := ProcessIncludesInFileWithOptions(nil, "", tmpDir, absDir, "", nil, plugin); err != nil {
			t.Fatalf("nil node error = %v", err)
		}
	})
}

// expandIncludeFile runs include processing the way packing does: chroot is the
// security boundary and packRoot is the directory fyaml was asked to pack.
func expandIncludeFile(t *testing.T, file, chroot, packRoot string, log logger.Logger) (string, error) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var node yaml.Node
	if err := yaml.Load(data, &node); err != nil {
		t.Fatalf("Failed to unmarshal %s: %v\n%s", file, err, data)
	}
	absChroot, err := filepath.Abs(chroot)
	if err != nil {
		t.Fatal(err)
	}
	absPack, err := filepath.Abs(packRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := ProcessIncludesInFileWithOptions(&node, file, filepath.Dir(file), absChroot, absPack, log); err != nil {
		return "", err
	}
	out, err := yaml.Dump(&node)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), nil
}

func TestDirectiveIncludePackRootFallback(t *testing.T) {
	t.Run("orb layout", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "steps:\n  - run: <<include(scripts/build.sh)>>\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "echo build\n")

		var buf bytes.Buffer
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, logger.New(&buf, true))
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "echo build") || strings.Contains(out, "<<include") {
			t.Fatalf("output = %s", out)
		}
		absPack, err := filepath.Abs(pack)
		if err != nil {
			t.Fatal(err)
		}
		log := buf.String()
		wantPath := filepath.Join(absPack, "scripts", "build.sh")
		if !strings.Contains(log, "<<include(scripts/build.sh)>> using pack root path "+wantPath) {
			t.Fatalf("log = %q, want pack root path %s", log, wantPath)
		}
		if strings.Contains(log, filepath.Join("jobs", "scripts")) {
			t.Fatalf("log used the file-relative path: %s", log)
		}
	})

	t.Run("quiet fallback does not log", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "steps:\n  - run: <<include(scripts/build.sh)>>\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "echo build\n")
		var buf bytes.Buffer
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, logger.New(&buf, false))
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "echo build") {
			t.Fatalf("output = %s", out)
		}
		if buf.Len() != 0 {
			t.Fatalf("log = %s", buf.String())
		}
	})

	t.Run("file-relative wins when both exist", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "steps:\n  - run: <<include(scripts/build.sh)>>\n")
		writeIncludeFile(t, pack, "jobs/scripts/build.sh", "from-file\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "from-root\n")
		var buf bytes.Buffer
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, logger.New(&buf, true))
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "from-file") || strings.Contains(out, "from-root") {
			t.Fatalf("output = %s", out)
		}
		if buf.Len() != 0 {
			t.Fatalf("file-relative hit should not log a fallback, log = %s", buf.String())
		}
	})

	t.Run("both missing names both paths", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "steps:\n  - run: <<include(scripts/build.sh)>>\n")
		_, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err == nil {
			t.Fatal("expected missing-file error")
		}
		absPack, absErr := filepath.Abs(pack)
		if absErr != nil {
			t.Fatal(absErr)
		}
		filePath := filepath.Join(absPack, "jobs", "scripts", "build.sh")
		rootPath := filepath.Join(absPack, "scripts", "build.sh")
		msg := err.Error()
		if !strings.Contains(msg, "could not open scripts/build.sh for inclusion (tried "+filePath+" and "+rootPath+")") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("missing at pack root names one path", func(t *testing.T) {
		pack := t.TempDir()
		writeIncludeFile(t, pack, "build.yml", "run: <<include(scripts/build.sh)>>\n")
		_, err := expandIncludeFile(t, filepath.Join(pack, "build.yml"), pack, pack, nil)
		if err == nil || !strings.Contains(err.Error(), "could not open scripts/build.sh for inclusion") || strings.Contains(err.Error(), "tried") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("fallback that escapes the root is rejected", func(t *testing.T) {
		parent := t.TempDir()
		writeIncludeFile(t, parent, "secret.sh", "SECRET\n")
		pack := filepath.Join(parent, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "steps:\n  - run: <<include(../secret.sh)>>\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err == nil {
			t.Fatalf("expected chroot error, got %s", out)
		}
		if !strings.Contains(err.Error(), "escapes chroot boundary") || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "tried") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("escaping file-relative path is not rescued", func(t *testing.T) {
		project := t.TempDir()
		pack := filepath.Join(project, "src")
		if err := os.MkdirAll(pack, 0700); err != nil {
			t.Fatal(err)
		}
		writeIncludeFile(t, project, "note.yml", "command: <<include(../secret.sh)>>\n")
		writeIncludeFile(t, project, "secret.sh", "SHOULD-NOT\n")
		out, err := expandIncludeFile(t, filepath.Join(project, "note.yml"), project, pack, nil)
		if err == nil {
			t.Fatalf("expected chroot error, got %s", out)
		}
		if !strings.Contains(err.Error(), "escapes chroot boundary") || strings.Contains(err.Error(), "SHOULD-NOT") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("absolute path does not fall back", func(t *testing.T) {
		pack := t.TempDir()
		absMissing := filepath.Join(pack, "really-missing.sh")
		writeIncludeFile(t, pack, "jobs/build.yml", fmt.Sprintf("command: \"<<include(%s)>>\"\n", absMissing))
		// A file beside the including file must not be read in place of the absolute path.
		writeIncludeFile(t, pack, "jobs/really-missing.sh", "FROM-FILE\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err == nil {
			t.Fatalf("expected missing absolute path, got %s", out)
		}
		if !strings.Contains(err.Error(), "could not open "+absMissing+" for inclusion") || strings.Contains(err.Error(), "tried") || strings.Contains(err.Error(), "FROM-FILE") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("embedded directive falls back on its own", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "run: \"echo <<include(scripts/local.sh)>> && echo <<include(scripts/build.sh)>>\"\n")
		writeIncludeFile(t, pack, "jobs/scripts/local.sh", "LOCAL")
		writeIncludeFile(t, pack, "scripts/build.sh", "ROOT")
		var buf bytes.Buffer
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, logger.New(&buf, true))
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "echo LOCAL && echo ROOT") {
			t.Fatalf("output = %s", out)
		}
		log := buf.String()
		if !strings.Contains(log, "<<include(scripts/build.sh)>> using pack root path ") || strings.Contains(log, "local.sh") {
			t.Fatalf("log = %s", log)
		}
	})

	t.Run("included file still falls back to the pack root", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "step: !include ../commands/run.yml\n")
		writeIncludeFile(t, pack, "commands/run.yml", "command: <<include(scripts/build.sh)>>\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "echo build\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "echo build") || strings.Contains(out, "<<include") {
			t.Fatalf("output = %s", out)
		}
	})

	t.Run("wider chroot does not replace the pack root", func(t *testing.T) {
		project := t.TempDir()
		pack := filepath.Join(project, "src")
		writeIncludeFile(t, project, "scripts/build.sh", "from-chroot\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "from-pack\n")
		writeIncludeFile(t, pack, "jobs/build.yml", "run: <<include(scripts/build.sh)>>\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), project, pack, nil)
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "from-pack") || strings.Contains(out, "from-chroot") {
			t.Fatalf("output = %s", out)
		}
	})

	t.Run("file only under chroot is not a fallback", func(t *testing.T) {
		project := t.TempDir()
		pack := filepath.Join(project, "src")
		writeIncludeFile(t, project, "scripts/build.sh", "from-chroot\n")
		writeIncludeFile(t, pack, "jobs/build.yml", "run: <<include(scripts/build.sh)>>\n")
		_, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), project, pack, nil)
		if err == nil {
			t.Fatal("expected missing-file error")
		}
		absPack, absErr := filepath.Abs(pack)
		if absErr != nil {
			t.Fatal(absErr)
		}
		absProject, absErr := filepath.Abs(project)
		if absErr != nil {
			t.Fatal(absErr)
		}
		msg := err.Error()
		if !strings.Contains(msg, filepath.Join(absPack, "jobs", "scripts", "build.sh")) || !strings.Contains(msg, filepath.Join(absPack, "scripts", "build.sh")) {
			t.Fatalf("error = %v", err)
		}
		if strings.Contains(msg, filepath.Join(absProject, "scripts", "build.sh")) || strings.Contains(msg, "from-chroot") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("!include does not fall back", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "config: !include scripts/defs.yml\n")
		writeIncludeFile(t, pack, "jobs/scripts/defs.yml", "from: file\n")
		writeIncludeFile(t, pack, "scripts/defs.yml", "from: root\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "from: file") || strings.Contains(out, "from: root") {
			t.Fatalf("output = %s", out)
		}

		writeIncludeFile(t, pack, "jobs/missing.yml", "config: !include scripts/defs.yml\n")
		if err := os.Remove(filepath.Join(pack, "jobs", "scripts", "defs.yml")); err != nil {
			t.Fatal(err)
		}
		out, err = expandIncludeFile(t, filepath.Join(pack, "jobs", "missing.yml"), pack, pack, nil)
		if err == nil {
			t.Fatalf("expected !include to miss the pack-root file, got %s", out)
		}
		if !strings.Contains(err.Error(), "could not open") || strings.Contains(err.Error(), "tried") || strings.Contains(err.Error(), "from: root") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("!include-text does not fall back", func(t *testing.T) {
		root := t.TempDir()
		pack := filepath.Join(root, "src")
		writeIncludeFile(t, pack, "jobs/build.yml", "command: !include-text scripts/build.sh\n")
		writeIncludeFile(t, pack, "jobs/scripts/build.sh", "from-file\n")
		writeIncludeFile(t, pack, "scripts/build.sh", "from-root\n")
		out, err := expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err != nil {
			t.Fatalf("expandIncludeFile() error = %v", err)
		}
		if !strings.Contains(out, "from-file") || strings.Contains(out, "from-root") {
			t.Fatalf("output = %s", out)
		}

		if err := os.Remove(filepath.Join(pack, "jobs", "scripts", "build.sh")); err != nil {
			t.Fatal(err)
		}
		out, err = expandIncludeFile(t, filepath.Join(pack, "jobs", "build.yml"), pack, pack, nil)
		if err == nil {
			t.Fatalf("expected !include-text to miss the pack-root file, got %s", out)
		}
		if !strings.Contains(err.Error(), "could not open") || strings.Contains(err.Error(), "tried") || strings.Contains(err.Error(), "from-root") {
			t.Fatalf("error = %v", err)
		}
	})
}
