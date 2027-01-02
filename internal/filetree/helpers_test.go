package filetree

import (
	"bytes"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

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
func dumpNode(t *testing.T, node *yaml.Node) string {
	t.Helper()
	var buf bytes.Buffer
	dumper, err := yaml.NewDumper(&buf, yaml.WithIndent(2))
	if err != nil {
		t.Fatalf("NewDumper: %v", err)
	}
	if err := dumper.Dump(node); err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if err := dumper.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}
