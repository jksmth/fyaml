package filetree

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
)

func TestJoinAnd(t *testing.T) {
	tests := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b"}, "a and b"},
		{[]string{"a", "b", "c"}, "a, b and c"},
	}
	for _, tt := range tests {
		if got := joinAnd(tt.in); got != tt.want {
			t.Errorf("joinAnd(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWarnSameNameFiles_NilNode(t *testing.T) {
	warnSameNameFiles(nil, nil)
}

func TestMarshal_SameNameAndTagClashWarnings(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"d/item.yml":  "from: yml\n",
		"d/item.yaml": "from: yaml\n",
		"d/item.json": `{"from":"json"}`,
		"@a.yml":      "!Foo\na: 1\n",
		"@a.yaml":     "!Bar\nb: 2\n",
		"other.yml":   "c: 3\n",
	}, nil)
	abs, err := filepath.Abs(dir)
	assertNoError(t, err)

	var logs strings.Builder
	opts := &Options{
		PackDir: abs,
		Mode:    ModeCanonical,
		Logger:  logger.New(&logs, false),
	}
	tree, err := NewTree(dir)
	assertNoError(t, err)
	_, err = tree.Marshal(opts)
	assertNoError(t, err)

	got := logs.String()
	for _, want := range []string{
		`[WARN] d/item.json, d/item.yaml and d/item.yml all set key "item"; they are merged in that order, later files win`,
		`[WARN] @a.yaml and @a.yml both merge into the parent map; they are merged in that order, later files win`,
		`[WARN] tag !Bar at @a.yaml:1:1 is replaced by !Foo at @a.yml:1:1`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
