package pack

import (
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// Test helpers - shared across test files

// asMapShared converts interface{} to map[interface{}]interface{} for test assertions.
// Handles both map[string]interface{} and map[interface{}]interface{}.
func asMapShared(t *testing.T, v interface{}) map[interface{}]interface{} {
	t.Helper()
	switch m := v.(type) {
	case *yaml.Node:
		var loaded interface{}
		assertNoError(t, m.Load(&loaded))
		return asMapShared(t, loaded)
	case map[interface{}]interface{}:
		return m
	case map[string]interface{}:
		result := make(map[interface{}]interface{}, len(m))
		for k, val := range m {
			result[k] = val
		}
		return result
	default:
		t.Fatalf("Expected map, got %T", v)
		return nil
	}
}

// assertNoError asserts that an error is nil. If the error is not nil, the test fails.
func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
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

// createTreeAndMarshal creates a tree from the given directory, marshals it to YAML,
// and returns the result as a map[interface{}]interface{}.
func createTreeAndMarshal(t *testing.T, dir string) map[interface{}]interface{} {
	t.Helper()
	tree, err := NewTree(dir)
	assertNoError(t, err)
	result, err := tree.Marshal(nil)
	assertNoError(t, err)
	return asMapShared(t, result)
}

// findNodeByName recursively searches the tree for a node with the matching name.
// Returns nil if not found.
func findNodeByName(t *testing.T, tree *Node, name string) *Node {
	t.Helper()
	if tree.Info.Name() == name {
		return tree
	}
	for _, child := range tree.Children {
		if found := findNodeByName(t, child, name); found != nil {
			return found
		}
	}
	return nil
}

// Tree building tests

func TestNewTree(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"sub_dir/sub_dir_file.yml": "entity:\n  id: example1\n  attributes:\n    name: sample name",
	}, []string{"empty_dir"})

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	if tree == nil {
		t.Fatal("NewTree() returned nil tree")
	}
	if tree.FullPath != tmpDir {
		t.Errorf("NewTree() FullPath = %v, want %v", tree.FullPath, tmpDir)
	}
	if tree.Info.Name() != filepath.Base(tmpDir) {
		t.Errorf("NewTree() Info.Name() = %v, want %v", tree.Info.Name(), filepath.Base(tmpDir))
	}
	if len(tree.Children) != 2 {
		t.Errorf("NewTree() Children length = %v, want 2", len(tree.Children))
	}
}

func TestNewTree_NonexistentDirectory(t *testing.T) {
	_, err := NewTree("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Fatal("NewTree() expected error for nonexistent directory")
	}
	if runtime.GOOS == "windows" {
		// Windows reports "The system cannot find the path specified."
		return
	}
	assertErrorContains(t, err, "no such file")
}

func TestNewTree_JSONFiles(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"entities/item1.json": `{"entity": {"id": "example1", "attributes": {"name": "sample name"}}}`,
	}, nil)

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	if tree == nil {
		t.Fatal("NewTree() returned nil tree")
	}

	resultMap := createTreeAndMarshal(t, tmpDir)

	entitiesMap := asMapShared(t, resultMap["entities"])
	item1Map := asMapShared(t, entitiesMap["item1"])
	entityMap := asMapShared(t, item1Map["entity"])

	if entityMap["id"] != "example1" {
		t.Errorf("Marshal() JSON content id not parsed correctly. Got: %v", entityMap["id"])
	}

	attributesMap := asMapShared(t, entityMap["attributes"])

	if attributesMap["name"] != "sample name" {
		t.Errorf("Marshal() JSON content name not parsed correctly. Got: %v", attributesMap["name"])
	}
}

func TestNewTree_JSONSpecialCase(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"entities/@common.json": `{"timeout": 30, "retries": 3}`,
		"entities/item1.yml":    "entity:\n  id: example1\n  attributes:\n    name: sample name",
	}, nil)

	resultMap := createTreeAndMarshal(t, tmpDir)
	entitiesMap := asMapShared(t, resultMap["entities"])

	timeout := entitiesMap["timeout"]
	if timeout != 30 && timeout != float64(30) {
		t.Errorf("Marshal() @common.json content not merged into entities map. Got timeout: %v (type: %T)", timeout, timeout)
	}
	if entitiesMap["item1"] == nil {
		t.Error("Marshal() item1.yml not found in entities map")
	}
}

func TestSpecialCaseDirectory(t *testing.T) {
	tmpDir := createTestDir(t, nil, []string{"@group1", "entities"})

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	atDirNode := findNodeByName(t, tree, "@group1")
	if atDirNode == nil {
		t.Fatal("Could not find @group1 node")
	}

	regularDirNode := findNodeByName(t, tree, "entities")
	if regularDirNode == nil {
		t.Fatal("Could not find entities node")
	}

	if !atDirNode.specialCaseDirectory() {
		t.Error("specialCaseDirectory() returned false for @group1 directory")
	}

	if regularDirNode.specialCaseDirectory() {
		t.Error("specialCaseDirectory() returned true for regular entities directory")
	}
}

func TestSpecialCaseFile(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"entities/@common.yml": "timeout: 30",
		"entities/item1.yml":   "entity:\n  id: example1",
	}, nil)

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	atFileNode := findNodeByName(t, tree, "@common.yml")
	if atFileNode == nil {
		t.Fatal("Could not find @common.yml node")
	}

	regularFileNode := findNodeByName(t, tree, "item1.yml")
	if regularFileNode == nil {
		t.Fatal("Could not find item1.yml node")
	}

	if !atFileNode.specialCase() {
		t.Error("specialCase() returned false for @common.yml file")
	}

	if regularFileNode.specialCase() {
		t.Error("specialCase() returned true for regular item1.yml file")
	}

	if atFileNode.specialCaseDirectory() {
		t.Error("specialCaseDirectory() returned true for @common.yml file (should only be true for directories)")
	}
}

func TestMarshal_DirectoryNamesKeepDots(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"v1.0/f.yml":  "from: v10\n",
		"v1.1/g.yml":  "from: v11\n",
		"a.b.c/g.yml": "from: abc\n",
		"1.0/y.yml":   "from: one\n",
		"dir/h.j.yml": "from: file\n",
	}, nil)

	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		t.Run(string(mode), func(t *testing.T) {
			tree, err := NewTree(tmpDir)
			assertNoError(t, err)
			opts := &Options{Chroot: tmpDir, Mode: mode}
			node, err := tree.Marshal(opts)
			assertNoError(t, err)
			out, err := filetree.EncodeYAML(node, opts)
			assertNoError(t, err)
			got := string(out)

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

			jsonOut, err := filetree.EncodeJSON(node, opts)
			assertNoError(t, err)
			jsonGot := string(jsonOut)
			for _, want := range []string{`"v1.0"`, `"v1.1"`, `"a.b.c"`, `"1.0"`, `"h.j"`} {
				if !strings.Contains(jsonGot, want) {
					t.Errorf("%s JSON missing %s:\n%s", mode, want, jsonGot)
				}
			}
		})
	}
}
