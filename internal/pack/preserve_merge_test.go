package pack

import (
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

func preservePack(t *testing.T, files map[string]string, anchors bool) (string, error) {
	t.Helper()
	dir := createTestDir(t, files, nil)
	tree, err := NewTree(dir)
	assertNoError(t, err)
	opts := &Options{
		Chroot:        dir,
		PackDir:       dir,
		Mode:          ModePreserve,
		MergeStrategy: MergeDeep,
		Anchors:       anchorScopeFlag(anchors),
		Logger:        logger.Nop(),
	}
	node, err := tree.Marshal(opts)
	if err != nil {
		return "", err
	}
	out, err := filetree.EncodeYAML(node, opts)
	assertNoError(t, err)
	return string(out), nil
}

func TestPreserveMerge_CombinesFiles(t *testing.T) {
	got, err := preservePack(t, map[string]string{
		"m/@one.yml": "<<: {a: 1}\nc: 3\n",
		"m/@two.yml": "<<: {b: 2}\nd: 4\n",
	}, false)
	assertNoError(t, err)
	if want := "m:\n  <<: [{b: 2}, {a: 1}]\n  c: 3\n  d: 4\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPreserveMerge_AliasesAndLists(t *testing.T) {
	got, err := preservePack(t, map[string]string{
		"@defs.yml":  "one: &one {a: 1}\ntwo: &two {b: 2}\n",
		"m/@one.yml": "<<: *one\nc: 3\n",
		"m/@two.yml": "<<: *two\nd: 4\n",
	}, true)
	assertNoError(t, err)
	if !strings.Contains(got, "<<: [*two, *one]") {
		t.Fatalf("aliases were not kept:\n%s", got)
	}

	got, err = preservePack(t, map[string]string{
		"m/@one.yml": "<<: [{a: 1}, {b: 2}]\nc: 3\n",
		"m/@two.yml": "<<: {d: 4}\ne: 5\n",
	}, false)
	assertNoError(t, err)
	if want := "m:\n  <<: [{d: 4}, {a: 1}, {b: 2}]\n  c: 3\n  e: 5\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPreserveMerge_ConflictAndReverse(t *testing.T) {
	_, err := preservePack(t, map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: two}\nd: 4\n",
	}, false)
	want := `key "b" merged by << at m/@two.yml:1:1 cannot override the key written at m/@one.yml:1:1 in preserve mode; use canonical mode`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}

	got, err := preservePack(t, map[string]string{
		"m/@one.yml": "<<: {b: one}\nc: 3\n",
		"m/@two.yml": "b: two\nd: 4\n",
	}, false)
	assertNoError(t, err)
	if want := "m:\n  <<: {b: one}\n  c: 3\n  b: two\n  d: 4\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	got, err = preservePack(t, map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: one}\nd: 4\n",
	}, false)
	assertNoError(t, err)
	if !strings.Contains(got, "b: one") || !strings.Contains(got, "<<: {b: one}") {
		t.Fatalf("same-value merge should stay:\n%s", got)
	}
}

func TestPreserveMerge_DeepNestedAndSequence(t *testing.T) {
	got, err := preservePack(t, map[string]string{
		"m/@one.yml": "cfg:\n  <<: {a: 1}\n  c: 3\nitems:\n  - <<: {a: 1}\n",
		"m/@two.yml": "cfg:\n  <<: {b: 2}\n  d: 4\n",
	}, false)
	assertNoError(t, err)
	if !strings.Contains(got, "<<: [{b: 2}, {a: 1}]") {
		t.Fatalf("deep merge should combine nested <<:\n%s", got)
	}

	_, err = preservePack(t, map[string]string{
		"m/@one.yml": "cfg:\n  b: one\n",
		"m/@two.yml": "cfg:\n  <<: {b: two}\n",
	}, false)
	if err == nil || !strings.Contains(err.Error(), `key "b" merged by <<`) {
		t.Fatalf("nested conflict error = %v", err)
	}
}

func TestResolvedEqual(t *testing.T) {
	if resolvedEqual(nil, nil) != true {
		t.Fatal("nil nodes should be equal")
	}
	if resolvedEqual(&yaml.Node{Kind: yaml.ScalarNode, Value: "1", Tag: "!!int"}, &yaml.Node{Kind: yaml.ScalarNode, Value: "1", Tag: "!!str"}) {
		t.Fatal("int 1 and string 1 should differ")
	}
	left := &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "a", Tag: "!!str"}}}
	right := &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "b", Tag: "!!str"}}}
	if resolvedEqual(left, right) {
		t.Fatal("different sequences should differ")
	}
	if !resolvedEqual(left, left) {
		t.Fatal("a sequence should equal itself")
	}
	maps := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "a", Tag: "!!str"},
		{Kind: yaml.ScalarNode, Value: "1", Tag: "!!str"},
	}}
	if !resolvedEqual(maps, maps) {
		t.Fatal("a map should equal itself")
	}
	if mergeItems(nil) != nil {
		t.Fatal("nil merge value has no items")
	}
	if _, _, _, ok := mappingMerge(nil); ok {
		t.Fatal("nil mapping has no merge key")
	}
	if checkPreserveMerges(nil, &Options{Mode: ModePreserve}) != nil {
		t.Fatal("nil tree should not fail")
	}
}
