package filetree

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func parseContent(t *testing.T, src string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	assertNoError(t, yaml.Load([]byte(src), &doc))
	return doc.Content[0]
}

// canonicalOf returns src resolved and written as canonical YAML and as JSON.
func canonicalOf(t *testing.T, src string, opts *Options) (yamlOut, jsonOut string) {
	t.Helper()
	resolved, err := resolveNode(parseContent(t, src), nil)
	assertNoError(t, err)
	j, err := EncodeJSON(resolved, opts)
	assertNoError(t, err)
	y, err := EncodeYAML(resolved, opts)
	assertNoError(t, err)
	return string(y), string(j)
}

func TestResolveNode_MergeKeys(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"own key wins wherever the merge key is", "x: &x {a: 1, b: 1}\nxx:\n  a: 0\n  <<: *x\nz:\n  <<: *x\n  a: 0\n",
			"x:\n  a: 1\n  b: 1\nxx:\n  a: 0\n  b: 1\nz:\n  a: 0\n  b: 1\n"},
		{"earlier source wins", "x: &x {a: 1}\nxx: &xx {a: 2, b: 2}\nz:\n  <<: [*x, *xx]\n",
			"x:\n  a: 1\nxx:\n  a: 2\n  b: 2\nz:\n  a: 1\n  b: 2\n"},
		{"inline source", "z:\n  <<: {a: 1}\n  b: 2\n", "z:\n  a: 1\n  b: 2\n"},
		{"nested merge", "x: &x {a: 1}\nxx: &xx\n  <<: *x\n  b: 2\nz:\n  <<: *xx\n",
			"x:\n  a: 1\nxx:\n  a: 1\n  b: 2\nz:\n  a: 1\n  b: 2\n"},
		{"quoted << is an ordinary key", "z:\n  \"<<\": {a: 1}\n", "z:\n  \"<<\":\n    a: 1\n"},
		{"explicit merge tag", "x: &x {a: 1}\nz:\n  !!merge <<: *x\n", "x:\n  a: 1\nz:\n  a: 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := canonicalOf(t, tt.src, nil)
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// Keys merged into a map keep their type. go-yaml's decoder turned them into the
// text they were written with when the map's own keys were all strings, and
// dropped null keys.
func TestResolveNode_MergedKeysKeepType(t *testing.T) {
	src := "x: &x\n  0x10: hex\n  true: bool\n  null: none\nxx:\n  <<: *x\n  name: a\n"
	got, gotJSON := canonicalOf(t, src, nil)
	wantMap := "  true: bool\n  0x10: hex\n  null: none\n"
	if want := "x:\n" + wantMap + "xx:\n" + wantMap + "  name: a\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, key := range []string{`"16": "hex"`, `"true": "bool"`, `"\u003cnil\u003e": "none"`} {
		if strings.Count(gotJSON, key) != 2 {
			t.Errorf("JSON should contain %s in both maps, got:\n%s", key, gotJSON)
		}
	}

	// The merged key 0x1 is the same key as the map's own 1, so the own value wins.
	got, _ = canonicalOf(t, "x: &x {0x1: merged}\nxx:\n  <<: *x\n  1: own\n", nil)
	if want := "x:\n  0x1: merged\nxx:\n  1: own\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestResolveNode_SameKeyTwoSpellings(t *testing.T) {
	got, gotJSON := canonicalOf(t, "1: first\na: 0\n0x1: last\n", nil)
	if want := "0x1: last\na: 0\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if want := "{\n  \"1\": \"last\",\n  \"a\": 0\n}"; gotJSON != want {
		t.Errorf("got:\n%s\nwant:\n%s", gotJSON, want)
	}
}

func TestResolveNode_Errors(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
	}{
		{"duplicate keys are all reported", "a: 1\na: 2\nb: 3\nb: 4\n",
			[]string{`line 2: mapping key "a" already defined at line 1`, `line 4: mapping key "b" already defined at line 3`}},
		{"duplicate keys in different maps", "x:\n  a: 1\n  a: 2\ny:\n  b: 1\n  b: 2\n",
			[]string{`mapping key "a" already defined at line 2`, `mapping key "b" already defined at line 5`}},
		{"duplicate text", "1: a\n\"1\": b\n", []string{`mapping key "1" already defined at line 1`}},
		{"two merge keys", "x: &x {a: 1}\ny:\n  <<: *x\n  <<: *x\n", []string{`mapping key "<<" already defined at line 3`}},
		{"merge a scalar", "y:\n  <<: 3\n", []string{"L2.C7: map merge requires map or sequence of maps as the value"}},
		{"merge a list of scalars", "y:\n  <<: [1]\n", []string{"map merge requires map or sequence of maps as the value"}},
		{"map key", "? {a: 1}\n: 2\n", []string{"cannot use a map or list as a map key"}},
		{"list key", "? [1]\n: 2\n", []string{"cannot use a map or list as a map key"}},
		{"bad value", "a: !!int abc\n", []string{"abc", "!!int"}},
		{"bad key", "!!int abc: 1\n", []string{"abc", "!!int"}},
		{"alias inside its own anchor", "a: &a\n  b: *a\n", []string{"L2.C6: anchor 'a' value contains itself"}},
		{"merge inside its own anchor", "a: &a\n  <<: *a\n", []string{"L2.C7: anchor 'a' value contains itself"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveNode(parseContent(t, tt.src), nil)
			for _, want := range tt.want {
				assertErrorContains(t, err, want)
			}
		})
	}
}

func TestResolveNode_ExcessiveAliasing(t *testing.T) {
	const levels = 12
	tests := map[string]func(i int) string{
		"aliases": func(i int) string {
			return fmt.Sprintf("m%d: &m%d [%s]\n", i, i, strings.Repeat(fmt.Sprintf("*m%d, ", i-1), 10))
		},
		"merges of empty maps": func(i int) string {
			return fmt.Sprintf("m%d: &m%d\n  <<: [%s]\n", i, i, strings.Repeat(fmt.Sprintf("*m%d, ", i-1), 10))
		},
	}
	for name, level := range tests {
		t.Run(name, func(t *testing.T) {
			src := "m0: &m0 {}\n"
			for i := 1; i < levels; i++ {
				src += level(i)
			}
			_, err := resolveNode(parseContent(t, src), nil)
			assertErrorContains(t, err, "document contains excessive aliasing")
		})
	}

	t.Run("many uses of one anchor are fine", func(t *testing.T) {
		src := "base: &base {a: 1, b: [1, 2, 3]}\n"
		for i := range 5000 {
			src += fmt.Sprintf("k%d:\n  <<: *base\n", i)
		}
		_, err := resolveNode(parseContent(t, src), nil)
		assertNoError(t, err)
	})
}

// Anchored nodes can be shared between files, so resolving must copy them.
func TestResolveNode_DoesNotModifyInput(t *testing.T) {
	const src = "x: &x\n  z: 0x10 # comment\n  a: !!binary |-\n    aGVs\n    bG8=\ny:\n  <<: *x\n  copy: *x\n"
	node := parseContent(t, src)
	resolved, err := resolveNode(node, nil)
	assertNoError(t, err)
	_, err = EncodeYAML(resolved, nil)
	assertNoError(t, err)
	if want := parseContent(t, src); !reflect.DeepEqual(node, want) {
		t.Errorf("input changed:\n%s\nwant:\n%s", dumpNode(t, node), dumpNode(t, want))
	}
}

func TestScalarValue_UntaggedUsesText(t *testing.T) {
	tests := map[string]any{"123": 123, "true": true, "": nil, "<<": "<<", "hello\n": "hello\n"}
	for text, want := range tests {
		resolved, err := resolveNode(&yaml.Node{Kind: yaml.ScalarNode, Value: text}, nil)
		assertNoError(t, err)
		got, err := scalarValue(resolved)
		assertNoError(t, err)
		if got != want {
			t.Errorf("scalarValue(%q) = %#v, want %#v", text, got, want)
		}
	}
}
