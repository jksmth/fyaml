package filetree

import "testing"

func TestEncodeYAML_KeepsCustomTags(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"scalars keep text and quotes", "a: !x 12\nb: !x \"12\"\nc: !x '12'\nd: !x 0755\ne: !x yes\nf: !x\ng: !x \"\"\nh: !x <<\n",
			"a: !x 12\nb: !x \"12\"\nc: !x '12'\nd: !x 0755\ne: !x yes\nf: !x\ng: !x \"\"\nh: !x <<\n"},
		{"block scalars", "a: !x |\n  1\n  2\nb: !x >-\n  1\n  2\n", "a: !x |\n  1\n  2\nb: !x >-\n  1 2\n"},
		{"maps are sorted and written as blocks", "a: !x {c: 010, b: !y [1]}\nd: !x {}\n", "a: !x\n  b: !y\n    - 1\n  c: 010\nd: !x {}\n"},
		{"lists", "a: !x [1, !y {b: 1}]\nb: !x []\n", "a: !x\n  - 1\n  - !y\n    b: 1\nb: !x []\n"},
		{"tag spellings", "%TAG !e! tag:example.com,2000:\n---\na: !<tag:example.com,2000:x> 1\nb: !e!x 1\nc: !<!x> 1\nd: !a.b::c/d-e 1\n",
			"a: !<tag:example.com,2000:x> 1\nb: !<tag:example.com,2000:x> 1\nc: !x 1\nd: !a.b::c/d-e 1\n"},
		{"keys sort by their text", "c: 1\n!x b: 2\na: 3\n!x \"10\": 4\n", "!x \"10\": 4\na: 3\n!x b: 2\nc: 1\n"},
		{"aliases repeat the tag", "a: &a !x {b: !y 1}\nc: *a\n", "a: !x\n  b: !y 1\nc: !x\n  b: !y 1\n"},
		{"a merge copies tagged entries but not the tag of the source", "a: &a !x {!k b: !y 1, c: 2}\nd:\n  <<: *a\n  c: 3\ne: !z\n  <<: *a\n",
			"a: !x\n  !k b: !y 1\n  c: 2\nd:\n  !k b: !y 1\n  c: 3\ne: !z\n  !k b: !y 1\n  c: 2\n"},
		{"a map's own key wins over a merged tagged key", "a: &a {!k b: 1}\nc:\n  <<: *a\n  b: 2\n", "a:\n  !k b: 1\nc:\n  b: 2\n"},
		{"core tags and the bare tag stay as written", "a: !!str 1\nb: !!int \"7\"\nc: ! 12\nd: ! {x: 1}\ne: !!map {x: !!null }\nf: !!binary gIGC\ng: !!float 1\nh: !!seq [!!bool true]\ni: !<tag:yaml.org,2002:str> 1\n!!merge <<: {j: !!timestamp 2020-01-01}\n",
			"a: !!str 1\nb: !!int \"7\"\nc: ! 12\nd:\n  x: 1\ne:\n  x: !!null\nf: !!binary gIGC\ng: !!float 1\nh:\n  - !!bool true\ni: !!str 1\nj: !!timestamp 2020-01-01\n"},
		{"!! tags that are not core tags", "a: !!set {w, v}\nb: !!omap [z: 010, x: 2]\nc: !!pairs\n  - z: 1\nd: !!value =\ne: !!foo 0755\nf: !!foo \"12\"\n!!foo g: !!foo\n",
			"a: !!set\n  v:\n  w:\nb: !!omap\n  - z: 010\n  - x: 2\nc: !!pairs\n  - z: 1\nd: !!value =\ne: !!foo 0755\nf: !!foo \"12\"\n!!foo g: !!foo\n"},
		{"!! tags are written in short form", "%TAG !y! tag:yaml.org,2002:\n---\na: !<tag:yaml.org,2002:set> {x}\nb: !y!foo 1\n", "a: !!set\n  x:\nb: !!foo 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := canonicalOf(t, tt.src, nil)
			if got != tt.want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			if again, _ := canonicalOf(t, got, nil); again != got {
				t.Errorf("packing the output again changed it:\n%s", again)
			}
		})
	}
}

func TestMarshalCanonical_CustomTagsAcrossFiles(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		strategy MergeStrategy
		want     string
	}{
		{"a replaced value takes its tag with it", map[string]string{"@a.yml": "a: !x 1\nb: 1\n", "@b.yml": "a: 2\nb: !y 2\n"}, MergeDeep,
			"a: 2\nb: !y 2\n"},
		{"a replaced map takes its tag with it", map[string]string{"@a.yml": "a: !x {b: 1}\n", "@b.yml": "a: {c: 2}\n"}, MergeShallow,
			"a:\n  c: 2\n"},
		{"merged maps keep the earlier tag", map[string]string{"@a.yml": "a: !x {b: 1}\n", "@b.yml": "a: {c: 2}\n"}, MergeDeep,
			"a: !x\n  b: 1\n  c: 2\n"},
		{"merged maps take the later tag", map[string]string{"@a.yml": "a: !x {b: 1}\nd: {e: 1}\n", "@b.yml": "a: !y {c: 2}\nd: !y {f: 2}\n"}, MergeDeep,
			"a: !y\n  b: 1\n  c: 2\nd: !y\n  e: 1\n  f: 2\n"},
		{"a tag does not make another key", map[string]string{"@a.yml": "!x a: 1\nb: 1\n!x c: 1\n", "@b.yml": "a: 2\n!x b: 2\n!y c: 2\n"}, MergeShallow,
			"!x a: 2\n!x b: 2\n!y c: 2\n"},
		{"documents in one file follow the same rules", map[string]string{"a.yml": "!x a: 1\nb: !x {c: 1}\n---\n!y\na: 2\nb: {d: 2}\n"}, MergeDeep,
			"!y\n!x a: 2\nb: !x\n  c: 1\n  d: 2\n"},
		{"a tag on a file goes to the map the file fills", map[string]string{"dir/@a.yml": "!x\na: 1\n", "dir/b.yml": "!y\nc: 1\n"}, MergeShallow,
			"dir: !x\n  a: 1\n  b: !y\n    c: 1\n"},
		{"a file extends a tagged key with its name", map[string]string{"dir/@a.yml": "!x b: !y {a: 1}\n", "dir/b.yml": "c: 1\n"}, MergeShallow,
			"dir:\n  !x b: !y\n    a: 1\n    c: 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := marshalCanonical(t, tt.files, tt.strategy); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestResolveNode_TaggedDuplicateKey(t *testing.T) {
	_, err := resolveNode(parseContent(t, "a: 1\n!x a: 2\n"), nil)
	assertErrorContains(t, err, `mapping key "a" already defined at line 1`)
}
