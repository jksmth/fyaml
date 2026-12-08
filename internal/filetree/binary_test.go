package filetree

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func parseContent(t *testing.T, src string) *yaml.Node {
	t.Helper()
	loader, err := yaml.NewLoader(strings.NewReader(src))
	if err != nil {
		t.Fatalf("NewLoader: %v", err)
	}
	var doc yaml.Node
	if err := loader.Load(&doc); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(doc.Content) == 0 {
		t.Fatal("empty document")
	}
	return doc.Content[0]
}

func dumpValue(t *testing.T, v interface{}) string {
	t.Helper()
	var buf bytes.Buffer
	dumper, err := yaml.NewDumper(&buf, (&Options{Indent: 2}).DumperOptions()...)
	if err != nil {
		t.Fatalf("NewDumper: %v", err)
	}
	if err := dumper.Dump(v); err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if err := dumper.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}

func snapshotNode(n *yaml.Node, out *[]string, seen map[*yaml.Node]bool) {
	if n == nil || seen[n] {
		return
	}
	seen[n] = true
	*out = append(*out, strings.Join([]string{
		n.Tag, n.Value, n.Anchor,
	}, "|"))
	snapshotNode(n.Alias, out, seen)
	for _, child := range n.Content {
		snapshotNode(child, out, seen)
	}
}

func TestDecodePreservingBinary_Nil(t *testing.T) {
	got, err := DecodePreservingBinary(nil)
	if err != nil {
		t.Fatalf("DecodePreservingBinary(nil) error = %v", err)
	}
	if got != nil {
		t.Fatalf("DecodePreservingBinary(nil) = %#v, want nil", got)
	}
}

func TestDecodePreservingBinary_FastPathMatchesLoad(t *testing.T) {
	src := "a: 1\nb: true\nc: hello\nd:\n  e: 2\nf:\n  - 3\n  - four\ng: null\n"
	node := parseContent(t, src)
	got, err := DecodePreservingBinary(node)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	var want interface{}
	if err := parseContent(t, src).Load(&want); err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fast path = %#v\nload = %#v", got, want)
	}
}

func TestDecodePreservingBinary_KeepsBinaryAndSiblings(t *testing.T) {
	src := "" +
		"count: 2\n" +
		"empty: null\n" +
		"enabled: true\n" +
		"items:\n" +
		"  - !!binary aGVsbG8=\n" +
		"  - 1\n" +
		"  - !!binary gIGC\n" +
		"name: hello\n" +
		"nested:\n" +
		"  blob: !!binary gIGC\n" +
		"raw: !!binary gIGC\n" +
		"text: !!binary aGVsbG8=\n"
	node := parseContent(t, src)
	var before []string
	snapshotNode(node, &before, map[*yaml.Node]bool{})

	got, err := DecodePreservingBinary(node)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	var after []string
	snapshotNode(node, &after, map[*yaml.Node]bool{})
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("input node was mutated\nbefore %#v\nafter %#v", before, after)
	}

	want := "" +
		"count: 2\n" +
		"empty: null\n" +
		"enabled: true\n" +
		"items:\n" +
		"  - !!binary aGVsbG8=\n" +
		"  - 1\n" +
		"  - !!binary gIGC\n" +
		"name: hello\n" +
		"nested:\n" +
		"  blob: !!binary gIGC\n" +
		"raw: !!binary gIGC\n" +
		"text: !!binary aGVsbG8=\n"
	if dumpValue(t, got) != want {
		t.Fatalf("dump =\n%s\nwant =\n%s", dumpValue(t, got), want)
	}
}

func TestDecodePreservingBinary_LongTag(t *testing.T) {
	node := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "blob"},
			{Kind: yaml.ScalarNode, Tag: binaryTagLong, Value: "gIGC", Style: yaml.TaggedStyle},
		},
	}
	got, err := DecodePreservingBinary(node)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dumpValue(t, got) != "blob: !!binary gIGC\n" {
		t.Fatalf("dump = %q", dumpValue(t, got))
	}
	if node.Content[1].Tag != binaryTagLong || node.Content[1].Value != "gIGC" {
		t.Fatalf("long-tag node mutated: %+v", node.Content[1])
	}
}

func TestDecodePreservingBinary_AliasOutsideTree(t *testing.T) {
	// Stands in for a cross-file anchor: the alias points at a node that is
	// not a child of the mapping being decoded.
	blob := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!binary", Value: "gIGC", Style: yaml.TaggedStyle}
	alias := &yaml.Node{Kind: yaml.AliasNode, Value: "b", Alias: blob}
	node := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "copied"},
			alias,
		},
	}
	got, err := DecodePreservingBinary(node)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dumpValue(t, got) != "copied: !!binary gIGC\n" {
		t.Fatalf("dump = %q", dumpValue(t, got))
	}
	if blob.Tag != "!!binary" || blob.Value != "gIGC" || blob.Style != yaml.TaggedStyle {
		t.Fatalf("shared binary node mutated: tag=%s value=%q style=%d", blob.Tag, blob.Value, blob.Style)
	}
}

func TestDecodePreservingBinary_BlockAndSpace(t *testing.T) {
	node := parseContent(t, "wrapped: !!binary |-\n  aGVs\n  bG8=\n")
	got, err := DecodePreservingBinary(node)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dumpValue(t, got) != "wrapped: !!binary |-\n  aGVs\n  bG8=\n" {
		t.Fatalf("yaml = %q", dumpValue(t, got))
	}
	b := got.(map[string]interface{})["wrapped"].(binaryScalar)
	if b.jsonText() != "aGVsbG8=" {
		t.Fatalf("json text = %q", b.jsonText())
	}
	out, err := b.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if string(out) != `"aGVsbG8="` {
		t.Fatalf("MarshalJSON = %s", out)
	}
	if b.String() != "aGVsbG8=" {
		t.Fatalf("String = %q", b.String())
	}
}

func TestDecodePreservingBinary_Cycles(t *testing.T) {
	alias := &yaml.Node{Kind: yaml.AliasNode, Value: "a"}
	cycle := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "a"},
			alias,
		},
	}
	alias.Alias = cycle
	if _, err := DecodePreservingBinary(cycle); err == nil {
		t.Fatal("cycle without binary: expected error")
	}

	alias = &yaml.Node{Kind: yaml.AliasNode, Value: "a"}
	cycle = &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "a"},
			alias,
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "blob"},
			{Kind: yaml.ScalarNode, Tag: "!!binary", Value: "gIGC", Style: yaml.TaggedStyle},
		},
	}
	alias.Alias = cycle
	if _, err := DecodePreservingBinary(cycle); err == nil {
		t.Fatal("cycle with binary: expected error")
	}
}

func TestBinaryHelpers_NilAndSeen(t *testing.T) {
	if isBinaryScalar(nil) {
		t.Fatal("nil scalar should not be binary")
	}
	if isBinaryTag("!!str") {
		t.Fatal("!!str is not binary")
	}
	if containsBinary(nil, map[*yaml.Node]bool{}) {
		t.Fatal("nil tree")
	}
	if cloneNode(nil, map[*yaml.Node]*yaml.Node{}) != nil {
		t.Fatal("clone nil")
	}

	plain := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}
	if containsBinary(plain, map[*yaml.Node]bool{plain: true}) {
		t.Fatal("seen node")
	}
	masks := newBinaryMasks()
	maskBinary(nil, masks, map[*yaml.Node]bool{})
	maskBinary(plain, masks, map[*yaml.Node]bool{plain: true})
	if plain.Value != "x" || plain.Tag != "!!str" {
		t.Fatalf("seen mask mutated node: %+v", plain)
	}
	replacement := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "replacement"}
	if cloneNode(plain, map[*yaml.Node]*yaml.Node{plain: replacement}) != replacement {
		t.Fatal("clone seen")
	}

	// Nil children are skipped.
	parent := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{nil, plain}}
	if containsBinary(parent, map[*yaml.Node]bool{}) {
		t.Fatal("plain child is not binary")
	}
	cloned := cloneNode(parent, map[*yaml.Node]*yaml.Node{})
	if len(cloned.Content) != 2 || cloned.Content[0] != nil || cloned.Content[1].Value != "x" {
		t.Fatalf("clone of nil child = %#v", cloned.Content)
	}
	maskBinary(parent, masks, map[*yaml.Node]bool{})
	if plain.Value != "x" {
		t.Fatal("mask changed a plain scalar")
	}

	if unmask(nil, map[string]binaryScalar{}) != nil {
		t.Fatal("unmask nil")
	}
	if unmask(42, map[string]binaryScalar{}) != 42 {
		t.Fatal("unmask default")
	}
	id := "\x00fyaml-binary-1"
	masks.nodes[id] = binaryScalar{value: "gIGC", style: yaml.TaggedStyle}
	if _, ok := unmask("plain", masks.nodes).(string); !ok {
		t.Fatal("unmask string miss")
	}
	if _, ok := unmask(id, masks.nodes).(binaryScalar); !ok {
		t.Fatal("unmask string hit")
	}

	promoted := unmask(map[string]interface{}{
		id:     "kept",
		"name": "plain",
	}, masks.nodes).(map[interface{}]interface{})
	if _, ok := promoted[binaryScalar{value: "gIGC", style: yaml.TaggedStyle}].(string); !ok {
		t.Fatalf("promoted key = %#v", promoted)
	}
	kept := unmask(map[string]interface{}{"name": id}, masks.nodes).(map[string]interface{})
	if _, ok := kept["name"].(binaryScalar); !ok {
		t.Fatalf("string map value = %#v", kept["name"])
	}
	general := unmask(map[interface{}]interface{}{
		true: []interface{}{id, "no"},
	}, masks.nodes).(map[interface{}]interface{})
	seq := general[true].([]interface{})
	if _, ok := seq[0].(binaryScalar); !ok || seq[1] != "no" {
		t.Fatalf("general map = %#v", general)
	}
}

func TestBinaryScalar_FoldedYAML(t *testing.T) {
	b := binaryScalar{value: "aGVs bG8=\n", style: yaml.TaggedStyle | yaml.FoldedStyle}
	got := dumpValue(t, map[string]interface{}{"blob": b})
	if got != "blob: !!binary aGVsbG8=\n" {
		t.Fatalf("folded dump = %q", got)
	}
}

func TestMarshal_BinaryCycleErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yml")
	src := "a: &a\n  b: *a\n  blob: !!binary gIGC\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, err := NewTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tree.Marshal(&Options{Mode: ModeCanonical, Indent: 2})
	if err == nil || !strings.Contains(err.Error(), "contains itself") {
		t.Fatalf("canonical cycle: %v", err)
	}
}

func TestStripBinarySpace(t *testing.T) {
	if stripBinarySpace("") != "" {
		t.Fatal("empty")
	}
	got := stripBinarySpace("aGVs\n\t bG8=\r\u00a0")
	if got != "aGVsbG8=" {
		t.Fatalf("strip = %q", got)
	}
	if stripBinarySpace("gIGC") != "gIGC" {
		t.Fatal("no whitespace")
	}
}
