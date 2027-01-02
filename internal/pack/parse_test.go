// Package filetree provides filesystem traversal for FYAML packing.
package pack

import (
	"errors"
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// parse_test.go contains tests for YAML parsing functions (parse.go).

func TestFormatUnknownAnchor(t *testing.T) {
	got, ok := formatUnknownAnchor("unknown anchor 'x' referenced", "m.yml", 3, 4)
	if !ok || got != `unknown anchor "x" in m.yml:3:4: referenced` {
		t.Fatalf("host message = %q, %v", got, ok)
	}
	got, ok = formatUnknownAnchor(`unknown anchor "d" in use.yml: it is defined in z.yml; use --anchors global`, "ignored.yml", 2, 8)
	if !ok || got != `unknown anchor "d" in use.yml:2:8: it is defined in z.yml; use --anchors global` {
		t.Fatalf("hint message = %q, %v", got, ok)
	}
	if _, ok := formatUnknownAnchor("mapping values are not allowed", "m.yml", 1, 1); ok {
		t.Fatal("syntax error treated as unknown anchor")
	}
	if _, _, ok := splitUnknownAnchor("unknown anchor x"); ok {
		t.Fatal("unquoted name treated as unknown anchor")
	}
	if text := unknownAnchorText("x", "", 0, 0, "referenced"); text != `unknown anchor "x": referenced` {
		t.Fatalf("unlocated message = %q", text)
	}
	if text := unknownAnchorText("x", "", 0, 0, ""); text != `unknown anchor "x"` {
		t.Fatalf("bare unlocated message = %q", text)
	}
	if text := unknownAnchorText("x", "m.yml", 1, 4, ""); text != `unknown anchor "x" in m.yml:1:4` {
		t.Fatalf("located message without reason = %q", text)
	}
	got, ok = formatUnknownAnchor(`unknown anchor "d" in use.yml`, "ignored.yml", 2, 8)
	if !ok || got != `unknown anchor "d" in use.yml:2:8` {
		t.Fatalf("hint without reason = %q, %v", got, ok)
	}
	if _, _, ok := splitUnknownAnchor("unknown anchor "); ok {
		t.Fatal("short message treated as unknown anchor")
	}
	if _, _, ok := splitUnknownAnchor(`unknown anchor "x`); ok {
		t.Fatal("unterminated quote treated as unknown anchor")
	}
	if formatYAMLError(yamlLoadError("b: *x\n"), "/abs/m.yml", "").Error() != `unknown anchor "x" in /abs/m.yml:1:4: referenced` {
		t.Fatal("empty anchor path should fall back to the file path")
	}
	if !isUnknownAnchorError(errors.New(`unknown anchor "x" in m.yml:1:1: referenced`)) || isUnknownAnchorError(nil) {
		t.Fatal("unknown anchor detection")
	}

	var node yaml.Node
	err := yaml.Load([]byte("b: *x\n"), &node)
	formatted := formatYAMLError(err, "/abs/m.yml", "m.yml")
	assertErrorContains(t, formatted, `unknown anchor "x" in m.yml:1:4: referenced`)
	if strings.Contains(formatted.Error(), "YAML/JSON syntax error") {
		t.Fatalf("formatted = %v", formatted)
	}
}

func yamlLoadError(src string) error {
	var node yaml.Node
	return yaml.Load([]byte(src), &node)
}

func TestFormatYAMLError_LoadErrors(t *testing.T) {
	testFile := "/test/path/file.yml"
	var out struct{ N int }
	err := yaml.Load([]byte("n: not_a_number"), &out)
	if err == nil {
		t.Fatal("expected type error from yaml.Load")
	}
	formatted := formatYAMLError(err, testFile, testFile)
	assertErrorContains(t, formatted, testFile)
	// Library returns *LoadErrors for type mismatches (PR #262); we format as "YAML/JSON type errors in"
	if _, ok := err.(*yaml.LoadErrors); ok {
		assertErrorContains(t, formatted, "YAML/JSON type errors in")
	}
}

func TestNormalizeYAML11Booleans(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
		wantBool bool
	}{
		{"unquoted on", "value: on", "true", true},
		{"unquoted off", "value: off", "false", true},
		{"unquoted yes", "value: yes", "true", true},
		{"unquoted no", "value: no", "false", true},
		{"unquoted y", "value: y", "true", true},
		{"unquoted n", "value: n", "false", true},
		{"unquoted Y", "value: Y", "true", true},
		{"unquoted N", "value: N", "false", true},
		{"unquoted Yes", "value: Yes", "true", true},
		{"unquoted No", "value: No", "false", true},
		{"unquoted ON", "value: ON", "true", true},
		{"unquoted OFF", "value: OFF", "false", true},
		{"unquoted On", "value: On", "true", true},
		{"unquoted Off", "value: Off", "false", true},
		{"unquoted YES", "value: YES", "true", true},
		{"unquoted NO", "value: NO", "false", true},
		{"double-quoted on", `value: "on"`, "on", false},
		{"double-quoted yes", `value: "yes"`, "yes", false},
		{"single-quoted on", "value: 'on'", "on", false},
		{"single-quoted yes", "value: 'yes'", "yes", false},
		{"unquoted true", "value: true", "true", true},
		{"unquoted false", "value: false", "false", true},
		{"unquoted norway", "value: norway", "norway", false},
		{"unquoted yesss", "value: yesss", "yesss", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var node yaml.Node
			if err := yaml.Load([]byte(tt.input), &node); err != nil {
				t.Fatalf("Failed to parse YAML: %v", err)
			}

			convertYAML11Booleans(&node, "", nil, false)

			var result map[string]interface{}
			if err := node.Load(&result); err != nil {
				t.Fatalf("Failed to decode node: %v", err)
			}

			val := result["value"]
			if tt.wantBool {
				boolVal, ok := val.(bool)
				if !ok {
					t.Errorf("Expected bool, got %T: %v", val, val)
					return
				}
				expectedBool := tt.expected == "true"
				if boolVal != expectedBool {
					t.Errorf("Got %v, want %v", boolVal, expectedBool)
				}
			} else {
				strVal, ok := val.(string)
				if !ok {
					t.Errorf("Expected string, got %T: %v", val, val)
					return
				}
				if strVal != tt.expected {
					t.Errorf("Got %q, want %q", strVal, tt.expected)
				}
			}
		})
	}
}

func TestNormalizeYAML11Booleans_Nested(t *testing.T) {
	input := `
config:
  enabled: on
  debug: off
  settings:
    verbose: yes
    quiet: "no"
  items:
    - active: on
    - active: "off"
`
	var node yaml.Node
	if err := yaml.Load([]byte(input), &node); err != nil {
		t.Fatalf("Failed to parse YAML: %v", err)
	}

	convertYAML11Booleans(&node, "", nil, false)

	var result map[string]interface{}
	if err := node.Load(&result); err != nil {
		t.Fatalf("Failed to decode node: %v", err)
	}

	config := result["config"].(map[string]interface{})

	if enabled, ok := config["enabled"].(bool); !ok || !enabled {
		t.Errorf("enabled should be bool true, got %T: %v", config["enabled"], config["enabled"])
	}
	if debug, ok := config["debug"].(bool); !ok || debug {
		t.Errorf("debug should be bool false, got %T: %v", config["debug"], config["debug"])
	}

	settings := config["settings"].(map[string]interface{})
	if verbose, ok := settings["verbose"].(bool); !ok || !verbose {
		t.Errorf("verbose should be bool true, got %T: %v", settings["verbose"], settings["verbose"])
	}
	if quiet, ok := settings["quiet"].(string); !ok || quiet != "no" {
		t.Errorf("quiet should be string 'no', got %T: %v", settings["quiet"], settings["quiet"])
	}

	items := config["items"].([]interface{})
	item0 := items[0].(map[string]interface{})
	if active, ok := item0["active"].(bool); !ok || !active {
		t.Errorf("items[0].active should be bool true, got %T: %v", item0["active"], item0["active"])
	}
	item1 := items[1].(map[string]interface{})
	if active, ok := item1["active"].(string); !ok || active != "off" {
		t.Errorf("items[1].active should be string 'off', got %T: %v", item1["active"], item1["active"])
	}
}

func TestParseYAMLFile_YAML11_KeysAndYN(t *testing.T) {
	const src = `on:
  push: {}
enabled: on
disabled: off
active: yes
inactive: no
letter_y: y
letter_n: n
`
	tests := []struct {
		name    string
		version string
	}{
		{name: "yaml 1.2", version: filetree.YAMLVersion12},
		{name: "yaml 1.1", version: filetree.YAMLVersion11},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{"config.yml": src}, nil)
			absDir, err := filepath.Abs(tmpDir)
			assertNoError(t, err)

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)
			configNode := findNodeByName(t, tree, "config.yml")
			if configNode == nil {
				t.Fatal("Could not find config.yml node")
			}

			result, err := configNode.parseYAMLFile(&Options{
				Chroot:      absDir,
				YAMLVersion: tt.version,
			})
			assertNoError(t, err)
			if result == nil || result.Kind != yaml.MappingNode {
				t.Fatalf("expected mapping, got %#v", result)
			}

			keys := map[string]*yaml.Node{}
			for i := 0; i+1 < len(result.Content); i += 2 {
				key := result.Content[i]
				keys[key.Value] = result.Content[i+1]
			}

			assertScalar := func(name, value string, wantBool bool) {
				t.Helper()
				n := keys[name]
				if n == nil {
					t.Fatalf("missing %s in %#v", name, keys)
				}
				if n.Value != value {
					t.Errorf("%s = %q, want %q", name, n.Value, value)
				}
				if gotBool := n.ShortTag() == "!!bool"; gotBool != wantBool {
					t.Errorf("%s bool = %v, want %v (tag %s)", name, gotBool, wantBool, n.Tag)
				}
			}
			if tt.version == filetree.YAMLVersion11 {
				if _, ok := keys["true"]; !ok {
					t.Fatal("YAML 1.1 should convert key on to true")
				}
				if keys["true"].Kind != yaml.MappingNode {
					t.Fatalf("key true should stay a mapping, got %#v", keys["true"])
				}
				assertScalar("enabled", "true", true)
				assertScalar("disabled", "false", true)
				assertScalar("active", "true", true)
				assertScalar("inactive", "false", true)
				assertScalar("letter_y", "true", true)
				assertScalar("letter_n", "false", true)
			} else {
				if keys["on"] == nil || keys["on"].Kind != yaml.MappingNode {
					t.Fatalf("key on should stay a mapping, got %#v", keys["on"])
				}
				assertScalar("enabled", "on", false)
				assertScalar("disabled", "off", false)
				assertScalar("active", "yes", false)
				assertScalar("inactive", "no", false)
				assertScalar("letter_y", "y", false)
				assertScalar("letter_n", "n", false)
			}
		})
	}
}

// --- Multi-document YAML file tests ---

func TestParseYAMLFile_MultiDocument_Canonical(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `timeout: 30
retries: 3
---
timeout: 60
debug: true`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
		Mode:   ModeCanonical,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	configNode := findNodeByName(t, tree, "config.yml")
	if configNode == nil {
		t.Fatal("Could not find config.yml node")
	}

	result, err := configNode.parseYAMLFile(opts)
	assertNoError(t, err)

	var content map[string]interface{}
	if err := result.Load(&content); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	// Verify merged result - later document overwrites timeout, adds debug
	if content["timeout"] != 60 {
		t.Errorf("Expected timeout=60 (from second document), got %v", content["timeout"])
	}
	if content["retries"] != 3 {
		t.Errorf("Expected retries=3 (from first document), got %v", content["retries"])
	}
	if content["debug"] != true {
		t.Errorf("Expected debug=true (from second document), got %v", content["debug"])
	}
}

func TestParseYAMLFile_MultiDocument_Preserve(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `# First document
timeout: 30
retries: 3
---
# Second document
timeout: 60
debug: true`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
		Mode:   ModePreserve,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	configNode := findNodeByName(t, tree, "config.yml")
	if configNode == nil {
		t.Fatal("Could not find config.yml node")
	}

	result, err := configNode.parseYAMLFile(opts)
	assertNoError(t, err)

	if result == nil {
		t.Fatal("Expected non-nil result")
	}

	// Verify it's a mapping node
	if result.Kind != yaml.MappingNode {
		t.Fatalf("Expected MappingNode, got %v", result.Kind)
	}

	// Decode to verify content
	var content map[string]interface{}
	if err := result.Load(&content); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	if content["timeout"] != 60 {
		t.Errorf("Expected timeout=60, got %v", content["timeout"])
	}
	if content["retries"] != 3 {
		t.Errorf("Expected retries=3, got %v", content["retries"])
	}
	if content["debug"] != true {
		t.Errorf("Expected debug=true, got %v", content["debug"])
	}
}

func TestParseYAMLFile_MultiDocument_AtFile(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"entities/@shared.yml": `timeout: 30
retries: 3
---
timeout: 60
debug: true`,
		"entities/item1.yml": `entity:
  id: example1`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
		Mode:   ModeCanonical,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	result, err := tree.Marshal(opts)
	assertNoError(t, err)

	resultMap := asMapShared(t, result)
	entitiesMap := asMapShared(t, resultMap["entities"])

	// @shared.yml content should be merged into entities (not under a key)
	if entitiesMap["timeout"] != 60 {
		t.Errorf("Expected timeout=60 from merged @shared.yml, got %v", entitiesMap["timeout"])
	}
	if entitiesMap["retries"] != 3 {
		t.Errorf("Expected retries=3 from merged @shared.yml, got %v", entitiesMap["retries"])
	}
	if entitiesMap["debug"] != true {
		t.Errorf("Expected debug=true from merged @shared.yml, got %v", entitiesMap["debug"])
	}

	// item1 should still be present
	if entitiesMap["item1"] == nil {
		t.Error("Expected item1 to be present in entities map")
	}
}

func TestParseYAMLFile_MultiDocument_RootFile(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"shared.yml": `timeout: 30
retries: 3
---
timeout: 60
debug: true`,
		"subdir/item.yml": `key: value`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
		Mode:   ModeCanonical,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	result, err := tree.Marshal(opts)
	assertNoError(t, err)

	resultMap := asMapShared(t, result)

	// Root file content should be merged at root level
	if resultMap["timeout"] != 60 {
		t.Errorf("Expected timeout=60 from merged root file, got %v", resultMap["timeout"])
	}
	if resultMap["retries"] != 3 {
		t.Errorf("Expected retries=3 from merged root file, got %v", resultMap["retries"])
	}
	if resultMap["debug"] != true {
		t.Errorf("Expected debug=true from merged root file, got %v", resultMap["debug"])
	}

	// Subdir should still be present
	if resultMap["subdir"] == nil {
		t.Error("Expected subdir to be present")
	}
}

func TestParseYAMLFile_MultiDocument_DeepMerge(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `settings:
  timeout: 30
  retries: 3
  nested:
    key1: value1
---
settings:
  timeout: 60
  nested:
    key2: value2`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot:        absDir,
		Mode:          ModeCanonical,
		MergeStrategy: MergeDeep,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	configNode := findNodeByName(t, tree, "config.yml")
	if configNode == nil {
		t.Fatal("Could not find config.yml node")
	}

	result, err := configNode.parseYAMLFile(opts)
	assertNoError(t, err)

	var content map[string]interface{}
	if err := result.Load(&content); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	settings := asMapShared(t, content["settings"])
	nested := asMapShared(t, settings["nested"])

	// Deep merge: timeout should be overwritten, nested should have both keys
	if settings["timeout"] != 60 {
		t.Errorf("Expected timeout=60 (overwritten), got %v", settings["timeout"])
	}
	if settings["retries"] != 3 {
		t.Errorf("Expected retries=3 (preserved), got %v", settings["retries"])
	}
	if nested["key1"] != "value1" {
		t.Errorf("Expected key1=value1 (from first doc), got %v", nested["key1"])
	}
	if nested["key2"] != "value2" {
		t.Errorf("Expected key2=value2 (from second doc), got %v", nested["key2"])
	}
}

func TestParseYAMLFile_MultiDocument_NonMapError(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `timeout: 30
---
- item1
- item2`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	configNode := findNodeByName(t, tree, "config.yml")
	if configNode == nil {
		t.Fatal("Could not find config.yml node")
	}

	_, err = configNode.parseYAMLFile(opts)
	if err == nil {
		t.Fatal("Expected error for non-map document, got nil")
	}

	if !strings.Contains(err.Error(), "expected map for document 2") {
		t.Errorf("Expected error message about non-map document, got: %v", err)
	}
}

func TestParseYAMLFile_UnsupportedYAMLVersion(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"svc.yml": "%YAML 2.0\n---\nname: svc\n",
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)
	node := findNodeByName(t, tree, "svc.yml")
	if node == nil {
		t.Fatal("Could not find svc.yml node")
	}

	_, err = node.parseYAMLFile(&Options{Chroot: absDir})
	if err == nil || !strings.Contains(err.Error(), "svc.yml") || !strings.Contains(err.Error(), "incompatible YAML document") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseYAMLFile_SingleDocument_Regression(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": `timeout: 30
retries: 3`,
	}, nil)

	absDir, err := filepath.Abs(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: absDir,
		Mode:   ModeCanonical,
	}

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	configNode := findNodeByName(t, tree, "config.yml")
	if configNode == nil {
		t.Fatal("Could not find config.yml node")
	}

	result, err := configNode.parseYAMLFile(opts)
	assertNoError(t, err)

	var content map[string]interface{}
	if err := result.Load(&content); err != nil {
		t.Fatalf("Failed to decode result: %v", err)
	}

	// Single document should work as before
	if content["timeout"] != 30 {
		t.Errorf("Expected timeout=30, got %v", content["timeout"])
	}
	if content["retries"] != 3 {
		t.Errorf("Expected retries=3, got %v", content["retries"])
	}
}
