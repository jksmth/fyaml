package pack

import (
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
)

// marshal_test.go contains tests for shared marshaling code (marshal.go).

func TestOptions_Log(t *testing.T) {
	t.Run("nil options", func(t *testing.T) {
		log := (*Options)(nil).Log()
		if log == nil {
			t.Error("Options.Log() should return a logger, not nil")
		}
		log.Debugf("test")
		log.Warnf("test")
	})

	t.Run("nil logger", func(t *testing.T) {
		opts := &Options{
			EnableIncludes: false,
			Chroot:         "/tmp",
			YAMLVersion:    filetree.YAMLVersion12,
			Logger:         nil,
		}
		log := opts.Log()
		if log == nil {
			t.Error("Options.Log() should return a logger, not nil")
		}
		log.Debugf("test")
		log.Warnf("test")
	})

	t.Run("with logger", func(t *testing.T) {
		var buf strings.Builder
		testLogger := logger.New(&buf, true)
		opts := &Options{
			EnableIncludes: false,
			Chroot:         "/tmp",
			YAMLVersion:    filetree.YAMLVersion12,
			Logger:         testLogger,
		}
		log := opts.Log()
		if log != testLogger {
			t.Error("Options.Log() should return the configured logger")
		}
		log.Debugf("test message")
		if !strings.Contains(buf.String(), "test message") {
			t.Error("Options.Log() should return the configured logger that actually logs")
		}
	})
}

func TestMarshal_DefaultsToCanonical(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": "z: 1 # comment\na: 2\n",
	}, nil)

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	opts := &Options{
		Chroot: tmpDir,
		Logger: logger.Nop(),
	}

	result, err := tree.Marshal(opts)
	assertNoError(t, err)

	out, err := filetree.EncodeYAML(result, opts)
	assertNoError(t, err)
	if string(out) != "a: 2\nz: 1\n" {
		t.Errorf("Default mode should be canonical, got:\n%s", out)
	}
}

func TestMarshal_NilOptsDefaultsToCanonical(t *testing.T) {
	tmpDir := createTestDir(t, map[string]string{
		"config.yml": "z: 1 # comment\na: 2\n",
	}, nil)

	tree, err := NewTree(tmpDir)
	assertNoError(t, err)

	result, err := tree.Marshal(nil)
	assertNoError(t, err)

	out, err := filetree.EncodeYAML(result, nil)
	assertNoError(t, err)
	if string(out) != "a: 2\nz: 1\n" {
		t.Errorf("nil opts should default to canonical mode, got:\n%s", out)
	}
}

// TestMarshal_InvalidYAML tests error handling for invalid YAML in both modes.
func TestMarshal_InvalidYAML(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
	}{
		{"canonical", ModeCanonical},
		{"preserve", ModePreserve},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{
				"another_dir/another_dir_file.yml": "1some: in: valid: yaml",
			}, nil)
			anotherDirFile := filepath.Join(tmpDir, "another_dir", "another_dir_file.yml")

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)

			opts := &Options{
				Chroot: tmpDir,
				Mode:   tt.mode,
				Logger: logger.Nop(),
			}

			_, err = tree.Marshal(opts)
			assertErrorContains(t, err, anotherDirFile)
			errStr := strings.ToLower(err.Error())
			if !strings.Contains(errStr, "yaml") && !strings.Contains(errStr, "json") {
				t.Errorf("yaml.Dump() error = %v, expected YAML/JSON parsing error", err)
			}
		})
	}
}

// TestMarshal_FormatYAMLError_ParserError tests error formatting for parser errors in both modes.
func TestMarshal_FormatYAMLError_ParserError(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
	}{
		{"canonical", ModeCanonical},
		{"preserve", ModePreserve},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{
				"test.yml": "key: [unclosed",
			}, nil)
			testFile := filepath.Join(tmpDir, "test.yml")

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)

			opts := &Options{
				Chroot: tmpDir,
				Mode:   tt.mode,
				Logger: logger.Nop(),
			}

			_, err = tree.Marshal(opts)
			assertErrorContains(t, err, "YAML/JSON syntax error in")
			if !strings.Contains(err.Error(), testFile) {
				t.Errorf("Expected file path in error message, got: %s", err.Error())
			}
			if !strings.Contains(err.Error(), ":") {
				t.Errorf("Expected position information (line:column) in error message, got: %s", err.Error())
			}
		})
	}
}

// TestMarshal_WithIncludes_ErrorCases tests include error handling in both modes.
func TestMarshal_WithIncludes_ErrorCases(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
	}{
		{"canonical", ModeCanonical},
		{"preserve", ModePreserve},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{
				"test.yml": `command: <<include(nonexistent.sh)>>`,
			}, nil)

			absDir, err := filepath.Abs(tmpDir)
			assertNoError(t, err)

			opts := &Options{
				EnableIncludes: true,
				Chroot:         absDir,
				Mode:           tt.mode,
				Logger:         logger.Nop(),
			}

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)

			testNode := findNodeByName(t, tree, "test.yml")
			if testNode == nil {
				t.Fatal("Could not find test.yml node")
			}

			_, err2 := testNode.marshalLeafNode(opts)
			assertErrorContains(t, err2, "file not found")
		})
	}
}

// TestMarshal_FileReadError tests file read error handling in both modes.
func TestMarshal_FileReadError(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
	}{
		{"canonical", ModeCanonical},
		{"preserve", ModePreserve},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("file mode 0000 does not make a file unreadable on Windows")
			}
			tmpDir := createTestDir(t, map[string]string{
				"test.yml": "key: value",
			}, nil)
			yamlFile := filepath.Join(tmpDir, "test.yml")

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)

			testNode := findNodeByName(t, tree, "test.yml")
			if testNode == nil {
				t.Fatal("Could not find test.yml node")
			}

			if err := os.Chmod(yamlFile, 0000); err != nil {
				t.Fatalf("Failed to chmod file: %v", err)
			}
			t.Cleanup(func() {
				_ = os.Chmod(yamlFile, 0600)
			})

			opts := &Options{
				Chroot: tmpDir,
				Mode:   tt.mode,
				Logger: logger.Nop(),
			}

			_, err2 := testNode.marshalLeafNode(opts)
			assertErrorContains(t, err2, "failed to read file")
		})
	}
}

// TestMarshal_NonMapTypeError tests non-map type error handling in both modes.
func TestMarshal_NonMapTypeError(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
	}{
		{"canonical", ModeCanonical},
		{"preserve", ModePreserve},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := createTestDir(t, map[string]string{
				"dir/scalar.yml": "just a string",
				"dir/map.yml":    "key: value",
			}, nil)

			tree, err := NewTree(tmpDir)
			assertNoError(t, err)

			dirNode := findNodeByName(t, tree, "dir")
			if dirNode == nil {
				t.Fatal("Could not find dir node")
			}

			opts := &Options{
				Chroot: tmpDir,
				Mode:   tt.mode,
				Logger: logger.Nop(),
			}

			_, err = dirNode.Marshal(opts)
			assertErrorContains(t, err, "expected map")
			assertErrorContains(t, err, "scalar.yml")
		})
	}
}
