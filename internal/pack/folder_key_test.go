package pack

import (
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

func marshalFolderPack(t *testing.T, files map[string]string, mode Mode) (*yaml.Node, error) {
	t.Helper()
	dir := createTestDir(t, files, nil)
	tree, err := NewTree(dir)
	assertNoError(t, err)
	opts := &Options{
		Chroot:        dir,
		PackDir:       dir,
		Mode:          mode,
		MergeStrategy: MergeShallow,
		Logger:        logger.Nop(),
	}
	return tree.Marshal(opts)
}

func TestFolderKey_ClashInBothModes(t *testing.T) {
	files := map[string]string{
		"@a.yml":    "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	}
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		_, err := marshalFolderPack(t, files, mode)
		if err == nil || err.Error() != want {
			t.Errorf("%s: error = %v, want %s", mode, err, want)
		}
	}
}

func TestFolderKey_ListAndFolderFirst(t *testing.T) {
	_, err := marshalFolderPack(t, map[string]string{
		"@a.yml":    "foo:\n  - 1\n",
		"foo/x.yml": "y: 2\n",
	}, ModeCanonical)
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("list error = %v, want %s", err, want)
	}

	_, err = marshalFolderPack(t, map[string]string{
		"0foo/x.yml": "y: 2\n",
		"@a.yml":     "0foo: 1\n",
	}, ModePreserve)
	want = `key "0foo" at @a.yml:1:1 is a value, but folder 0foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("folder-first error = %v, want %s", err, want)
	}
}

func TestFolderKey_MapAndMapStillMerge(t *testing.T) {
	node, err := marshalFolderPack(t, map[string]string{
		"@a.yml":    "foo:\n  a: 1\n",
		"foo/x.yml": "y: 2\n",
	}, ModeCanonical)
	assertNoError(t, err)
	opts := &Options{Mode: ModeCanonical}
	out, err := filetree.EncodeYAML(node, opts)
	assertNoError(t, err)
	if want := "foo:\n  a: 1\n  x:\n    y: 2\n"; string(out) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestFolderKey_AtDirAndMergeKey(t *testing.T) {
	_, err := marshalFolderPack(t, map[string]string{
		"@a.yml":       "foo: 1\n",
		"@g/foo/x.yml": "y: 2\n",
	}, ModeCanonical)
	want := `key "foo" at @a.yml:1:1 is a value, but folder @g/foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("@dir folder error = %v, want %s", err, want)
	}

	_, err = marshalFolderPack(t, map[string]string{
		"@a.yml":    "<<: {foo: 1}\n",
		"foo/x.yml": "y: 2\n",
	}, ModePreserve)
	want = `key "foo" at @a.yml:1:6 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("merge-key error = %v, want %s", err, want)
	}

	_, err = marshalFolderPack(t, map[string]string{
		"foo/x.yml": "y: 2\n",
		"z.yml":     "<<: {foo: 1}\n",
	}, ModePreserve)
	want = `key "foo" at z.yml:1:6 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("later merge-key error = %v, want %s", err, want)
	}
}

func TestFolderKey_AliasMapMerges(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":    "v: &v {a: 1}\nfoo: *v\n",
		"foo/x.yml": "y: 2\n",
	}, nil)
	tree, err := NewTree(dir)
	assertNoError(t, err)
	opts := &Options{
		Chroot:  dir,
		PackDir: dir,
		Mode:    ModePreserve,
		Anchors: "global",
		Logger:  logger.Nop(),
	}
	node, err := tree.Marshal(opts)
	assertNoError(t, err)
	out, err := filetree.EncodeYAML(node, opts)
	assertNoError(t, err)
	if want := "v: &v {a: 1}\nfoo: {a: 1, x: {y: 2}}\n"; string(out) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestFolderKey_ErrorText(t *testing.T) {
	err := &FolderKeyError{key: "foo", at: "@a.yml:1:1", folder: "foo/"}
	if got := err.Error(); got != `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map` {
		t.Fatalf("Error() = %s", got)
	}
}
