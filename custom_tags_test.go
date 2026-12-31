package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

// warnings is a Logger that keeps warnings, as a library caller might.
type warnings struct{ got []string }

func (w *warnings) Debugf(string, ...interface{}) {}
func (w *warnings) Warnf(format string, args ...interface{}) {
	w.got = append(w.got, fmt.Sprintf(format, args...))
}

func packWarnings(t *testing.T, opts PackOptions) (out string, warned []string) {
	t.Helper()
	w := &warnings{}
	opts.Logger = w
	result, err := Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	return string(result), w.got
}

func TestPack_CustomTags_Golden(t *testing.T) {
	const input = "testdata/custom-tags/input"
	for _, tt := range []struct {
		mode     Mode
		format   Format
		golden   string
		warnings int
	}{
		{ModeCanonical, FormatYAML, "expected-canonical.yml", 0},
		{ModePreserve, FormatYAML, "expected-preserve.yml", 0},
		{ModeCanonical, FormatJSON, "expected.json", 13},
		{ModePreserve, FormatJSON, "expected.json", 13},
	} {
		t.Run(string(tt.mode)+"/"+string(tt.format), func(t *testing.T) {
			want, err := os.ReadFile("testdata/custom-tags/" + tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			got, warned := packWarnings(t, PackOptions{Dir: input, Mode: tt.mode, Format: tt.format})
			if tt.format == FormatJSON {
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
		{name: "standard tags and the bare tag are applied, not dropped",
			files: map[string]string{"a.yml": "a: !!str 1\nb: !!binary gIGC\nc: ! 12\nd: ! {x: 1}\n"}},
		{name: "a value replaced by a later file is not reported",
			files: map[string]string{"@a.yml": "x: !Old 1\n", "@b.yml": "x: 2\n"}},
		{name: "a tag on a whole file",
			files: map[string]string{"a.yml": "!Root\na: 1\n", "sub/b.yml": "!Item\nb: 1\n"},
			want:  []string{"!Root at a.yml:1:1", "!Item at sub/b.yml:1:1"}},
		{name: "a tag used through aliases and merges is reported once",
			files: map[string]string{"a.yml": "a: &a !A {b: !B 1}\nc: *a\nd: [*a, *a]\ne: {<<: *a}\n"},
			want:  []string{"!A at a.yml:1:4", "!B at a.yml:1:14"}},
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
		for _, mode := range []Mode{ModeCanonical, ModePreserve} {
			t.Run(tt.name+"/"+string(mode), func(t *testing.T) {
				opts := PackOptions{Dir: createTestDir(t, tt.files), Format: FormatJSON, Mode: mode, EnableAnchors: tt.anchors}
				if tt.off {
					opts.Includes = IncludesOff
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

func TestPack_CustomTags_IncludesOff(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "x: !include f.yml\n"})
	got, warned := packWarnings(t, PackOptions{Dir: dir, Includes: IncludesOff})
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
		for _, mode := range []Mode{ModeCanonical, ModePreserve} {
			for _, format := range []Format{FormatYAML, FormatJSON} {
				t.Run(fmt.Sprintf("%s/%s/%s", tt.name, mode, format), func(t *testing.T) {
					w := &warnings{}
					_, err := Pack(context.Background(), PackOptions{
						Dir: createTestDir(t, tt.files), Mode: mode, Format: format, EnableAnchors: tt.anchors, Logger: w,
					})
					if err == nil || !strings.Contains(err.Error(), tt.want+": this tag is reserved for a future version of fyaml") {
						t.Fatalf("error = %v, want %s", err, tt.want)
					}
					if len(w.got) != 0 {
						t.Errorf("unexpected warnings: %q", w.got)
					}
				})
			}
		}
	}

	dir := createTestDir(t, map[string]string{"a.yml": "a: !hidden 1\nb: !Hide 2\n"})
	got, _ := packWarnings(t, PackOptions{Dir: dir})
	assertPack(t, got, "a: !hidden 1\nb: !Hide 2\n")
}
