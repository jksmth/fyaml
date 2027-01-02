package pack

import (
	"context"
	"path/filepath"
	"testing"
)

func TestYAMLValuesEqual_NormalizedMaps(t *testing.T) {
	if !yamlValuesEqual(map[any]any{"a": []any{1, 2}}, map[string]any{"a": []any{1, 2}}) {
		t.Fatal("normalized maps and lists should compare equal")
	}
}

func TestCheckPreserveReadsBack_EdgeCases(t *testing.T) {
	ctx := context.Background()
	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	opts := Request{Dir: dir}

	if err := checkPreserveReadsBack(ctx, opts, nil, `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	if err := checkPreserveReadsBack(ctx, opts, []byte("a: [\n"), `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	if err := checkPreserveReadsBack(ctx, opts, []byte("a: 1\n"), `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	bad := opts
	bad.Dir = filepath.Join(dir, "missing")
	if err := checkPreserveReadsBack(ctx, bad, []byte("a: 1\n"), `"a" at 1:1 and 2:1`); err == nil {
		t.Fatal("canonical pack of a missing directory should fail")
	}
}
