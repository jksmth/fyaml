package fyaml_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func anchorsSetting(on bool) fyaml.AnchorScope {
	if on {
		return fyaml.AnchorsGlobal
	}
	return ""
}

func packWarnings(t *testing.T, opts fyaml.PackOptions) (out string, warned []string) {
	t.Helper()
	w := &testLogger{}
	opts.Logger = w
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	return string(result), w.lines()
}

func TestPack_CustomTags_Golden(t *testing.T) {
	const input = "testdata/custom-tags/input"
	for _, tt := range []struct {
		mode     fyaml.Mode
		format   fyaml.Format
		golden   string
		warnings int
	}{
		{fyaml.ModeCanonical, fyaml.FormatYAML, "expected-canonical.yml", 1},
		{fyaml.ModePreserve, fyaml.FormatYAML, "expected-preserve.yml", 0},
		{fyaml.ModeCanonical, fyaml.FormatJSON, "expected.json", 16},
		{fyaml.ModePreserve, fyaml.FormatJSON, "expected.json", 16},
	} {
		t.Run(string(tt.mode)+"/"+string(tt.format), func(t *testing.T) {
			want, err := os.ReadFile("testdata/custom-tags/" + tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			got, warned := packWarnings(t, fyaml.PackOptions{Dir: input, Mode: tt.mode, Format: tt.format})
			if tt.format == fyaml.FormatJSON {
				want = bytes.TrimSuffix(want, []byte("\n"))
			}
			assertPack(t, got, string(want))
			if len(warned) != tt.warnings {
				t.Errorf("got %d warnings, want %d:\n%s", len(warned), tt.warnings, strings.Join(warned, "\n"))
			}
		})
	}
}

func TestPack_CustomTags_JSONWarnings(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		anchors bool
		off     bool // includes off
		want    []string
	}{
		{name: "scalar, map, list, and key",
			files: map[string]string{"sub/a.yml": "s: !Ref x\nm: !M {a: 1}\nl: !L\n  - !<tag:example.com,2000:x> 1\n!K k: 1\n"},
			want:  []string{"!Ref at sub/a.yml:1:4", "!M at sub/a.yml:2:4", "!L at sub/a.yml:3:4", "!<tag:example.com,2000:x> at sub/a.yml:4:5", "!K at sub/a.yml:5:1"}},
		{name: "core tags and the bare tag are applied, not dropped",
			files: map[string]string{"a.yml": "a: !!str 1\nb: !!binary gIGC\nc: ! 12\nd: ! {x: 1}\n"}},
		{name: "!! tags that are not core tags",
			files: map[string]string{"a.yml": "a: !!set {x}\nb: !!omap [x: 1]\nc: !<tag:yaml.org,2002:foo> 1\n!!foo d: 1\n"},
			want:  []string{"!!set at a.yml:1:4", "!!omap at a.yml:2:4", "!!foo at a.yml:3:4", "!!foo at a.yml:4:1"}},
		{name: "a value replaced by a later file is not reported",
			files: map[string]string{"@a.yml": "x: !Old 1\n", "@b.yml": "x: 2\n"}},
		{name: "a tag on a whole file",
			files: map[string]string{"a.yml": "!Root\na: 1\n", "sub/b.yml": "!Item\nb: 1\n"},
			want:  []string{"!Root at a.yml:1:1", "!Item at sub/b.yml:1:1"}},
		{name: "a tag used through aliases and merges is reported once",
			files: map[string]string{"a.yml": "a: &a !A {b: !B 1}\nc: *a\nd: [*a, *a]\ne: &e {f: !E 1}\ng: {<<: *e}\n"},
			want:  []string{"!A at a.yml:1:4", "!B at a.yml:1:14", "!E at a.yml:4:11"}},
		{name: "a tag in an included file is reported once, in that file",
			files: map[string]string{
				"a.yml": "x: !include .inc/ref.yml\ny: !include .inc/ref.yml\nz: !include .inc/map.yml\n", ".inc/ref.yml": "!Ref v\n",
				".inc/map.yml": "n: !include deep.yml\n", ".inc/deep.yml": "\n!Deep [1]\n",
			},
			want: []string{"!Ref at .inc/ref.yml:1:1", "!Deep at .inc/deep.yml:2:1"}},
		{name: "a tag reached through another file's anchor",
			files:   map[string]string{"a.yml": "x: *z\n", "b.yml": "z: &z !Ref v\n"},
			anchors: true,
			want:    []string{"!Ref at b.yml:1:4"}},
		{name: "a tag reached through another file's anchor without includes",
			files:   map[string]string{"a.yml": "x: *z\n", "b.yml": "z: &z !Ref v\n"},
			anchors: true, off: true,
			want: []string{"!Ref at b.yml:1:4"}},
	}
	for _, tt := range tests {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			t.Run(tt.name+"/"+string(mode), func(t *testing.T) {
				opts := fyaml.PackOptions{Dir: createTestDir(t, tt.files), Format: fyaml.FormatJSON, Mode: mode, Anchors: anchorsSetting(tt.anchors)}
				if tt.off {
					opts.Includes = fyaml.IncludesOff
				}
				_, warned := packWarnings(t, opts)
				var want []string
				for _, w := range tt.want {
					want = append(want, w+" was dropped because JSON has no tags")
				}
				if got, want := strings.Join(warned, "\n"), strings.Join(want, "\n"); got != want {
					t.Errorf("got:\n%s\nwant:\n%s", got, want)
				}
			})
		}
	}
}

func TestPack_CustomTags_MergeSourceWarnings(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string // tag and place, for each warning about a merge
	}{
		{"map", map[string]string{"sub/a.yml": "x:\n  <<: !T {a: 1}\n  b: 2\n"}, []string{"!T at sub/a.yml:2:7"}},
		{"list and its items", map[string]string{"a.yml": "x: {<<: !L [!T {a: 1}, {b: 1}, !!set {c}]}\n"},
			[]string{"!L at a.yml:1:9", "!T at a.yml:1:13", "!!set at a.yml:1:32"}},
		{"nested", map[string]string{"a.yml": "x: {<<: !T {<<: !U {a: 1}}}\n"}, []string{"!T at a.yml:1:9", "!U at a.yml:1:17"}},
		{"top level of merged files", map[string]string{"@a.yml": "<<: !T {a: 1}\n", "@b.yml": "b: 1\n", "sub/c.yml": "<<: !U {c: 1}\n"},
			[]string{"!T at @a.yml:1:5", "!U at sub/c.yml:1:5"}},
		{"included file", map[string]string{"a.yml": "x: {<<: !include .m.yml}\ny: {<<: !include .m.yml}\n", ".m.yml": "!T\na: 1\n"},
			[]string{"!T at .m.yml:1:1"}},
		{"reached through aliases", map[string]string{"a.yml": "x: &x {<<: !T {a: 1}}\ny: *x\nz: {<<: *x}\n"}, []string{"!T at a.yml:1:12"}},
		{"alias of a tagged map", map[string]string{"sub/a.yml": "base: &b !T {k: 1}\nm: {<<: *b, j: 2}\n"}, []string{"!T at sub/a.yml:2:9"}},
		{"each use of an alias", map[string]string{"a.yml": "b: &b !T {k: 1}\nm: &m {<<: *b}\nn: {<<: [*b, {j: 1}]}\no: *m\np: {<<: *m}\n"},
			[]string{"!T at a.yml:2:12", "!T at a.yml:3:10"}},
		{"alias of an anchor in another file", map[string]string{"a.yml": "b: &b !T {k: 1}\n", "m.yml": "x: {<<: *b}\n"}, []string{"!T at m.yml:1:9"}},
		{"alias in an included file", map[string]string{"a.yml": "x: !include .m.yml\ny: !include .m.yml\n", ".m.yml": "b: &b !T {k: 1}\nm: {<<: *b}\n"},
			[]string{"!T at .m.yml:2:9"}},
		{"alias used as a value", map[string]string{"a.yml": "b: &b !T {k: 1}\nm: *b\n"}, nil},
		{"replaced by a later file", map[string]string{"@a.yml": "x: {<<: !T {a: 1}}\n", "@b.yml": "x: 1\n"}, nil},
	}
	for _, tt := range tests {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
				t.Run(fmt.Sprintf("%s/%s/%s", tt.name, mode, format), func(t *testing.T) {
					const reason = " was dropped because << copies only the entries of a map"
					_, all := packWarnings(t, fyaml.PackOptions{
						Dir: createTestDir(t, tt.files), Mode: mode, Format: format, Anchors: fyaml.AnchorsGlobal,
					})
					var warned, want []string
					for _, w := range all {
						if strings.HasSuffix(w, reason) {
							warned = append(warned, w)
						}
					}
					if mode == fyaml.ModeCanonical || format == fyaml.FormatJSON { // preserve YAML keeps the merge and its tag
						for _, w := range tt.want {
							want = append(want, w+reason)
						}
					}
					if got, want := strings.Join(warned, "\n"), strings.Join(want, "\n"); got != want {
						t.Errorf("got:\n%s\nwant:\n%s", got, want)
					}
				})
			}
		}
	}
}

func TestPack_CustomTags_IncludesOff(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "x: !include f.yml\n"})
	got, warned := packWarnings(t, fyaml.PackOptions{Dir: dir, Includes: fyaml.IncludesOff})
	assertPack(t, got, "x: !include f.yml\n")
	if len(warned) != 1 {
		t.Errorf("warnings = %q, want only the --includes one", warned)
	}
}

func TestPack_HideTagIsReserved(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		anchors bool
		want    string
	}{
		{"value", map[string]string{"sub/a.yml": "a: 1\nb: !hide 1\n"}, false, "!hide at sub/a.yml:2:4"},
		{"map", map[string]string{"a.yml": "a: !hide {b: 1}\n"}, false, "!hide at a.yml:1:4"},
		{"list item", map[string]string{"a.yml": "a:\n  - !hide 1\n"}, false, "!hide at a.yml:2:5"},
		{"key", map[string]string{"a.yml": "!hide a: 1\n"}, false, "!hide at a.yml:1:1"},
		{"whole file", map[string]string{"a.yml": "!hide\na: 1\n"}, false, "!hide at a.yml:1:1"},
		{"verbatim", map[string]string{"a.yml": "a: !<!hide> 1\n"}, false, "!hide at a.yml:1:4"},
		{"replaced value", map[string]string{"@a.yml": "a: !hide 1\n", "@b.yml": "a: 2\n"}, false, "!hide at @a.yml:1:4"},
		{"included file", map[string]string{"a.yml": "a: !include .h.yml\n", ".h.yml": "b: !hide 1\n"}, false, "!hide at .h.yml:1:4"},
		{"included file with anchors", map[string]string{"a.yml": "a: !include .h.yml\n", ".h.yml": "b: !hide 1\n"}, true, "!hide at .h.yml:1:4"},
		{"anchor used in another file", map[string]string{"a.yml": "a: *h\n", "b.yml": "b: !hide &h 1\n"}, true, "!hide at b.yml:1:4"},
	}
	for _, tt := range tests {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
				t.Run(fmt.Sprintf("%s/%s/%s", tt.name, mode, format), func(t *testing.T) {
					w := &testLogger{}
					_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
						Dir: createTestDir(t, tt.files), Mode: mode, Format: format, Anchors: anchorsSetting(tt.anchors), Logger: w,
					})
					want := tt.want + ": this tag is reserved for a future version of fyaml"
					if err == nil || err.Error() != want {
						t.Fatalf("error = %v, want %s", err, want)
					}
					if len(w.lines()) != 0 {
						t.Errorf("unexpected warnings: %q", w.lines())
					}
				})
			}
		}
	}

	dir := createTestDir(t, map[string]string{"a.yml": "a: !hidden 1\nb: !Hide 2\n"})
	got, _ := packWarnings(t, fyaml.PackOptions{Dir: dir})
	assertPack(t, got, "a: !hidden 1\nb: !Hide 2\n")
}
