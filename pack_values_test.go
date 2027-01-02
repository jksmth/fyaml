package fyaml_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_Values_Golden(t *testing.T) {
	const input = "testdata/values/input"
	for _, tt := range []struct {
		name            string
		mode            fyaml.Mode
		format          fyaml.Format
		normalizeValues bool
		golden          string
	}{
		{"canonical", fyaml.ModeCanonical, fyaml.FormatYAML, false, "expected-canonical.yml"},
		{"normalized", fyaml.ModeCanonical, fyaml.FormatYAML, true, "expected-normalized.yml"},
		{"preserve", fyaml.ModePreserve, fyaml.FormatYAML, false, "expected-preserve.yml"},
		{"json", fyaml.ModeCanonical, fyaml.FormatJSON, false, "expected.json"},
		{"json-normalized", fyaml.ModeCanonical, fyaml.FormatJSON, true, "expected.json"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/values/" + tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:             input,
				Mode:            tt.mode,
				Format:          tt.format,
				NormalizeValues: tt.normalizeValues,
			})
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if tt.format == fyaml.FormatJSON {
				want = bytes.TrimSuffix(want, []byte("\n"))
			}
			assertPack(t, string(got), string(want))
		})
	}
}

func TestPack_NormalizeValuesPreserveError(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "n: 0755\n"})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
		Dir:             dir,
		Mode:            fyaml.ModePreserve,
		NormalizeValues: true,
	})
	if err != fyaml.ErrNormalizeValuesPreserve {
		t.Fatalf("error = %v, want ErrNormalizeValuesPreserve", err)
	}
}

func TestPack_KeepAsWritten_RoundTrip(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		input := filepath.Join("testdata", entry.Name(), "input")
		if _, err := os.Stat(input); err != nil {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			opts := fyaml.PackOptions{Dir: input, Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML}
			if entry.Name() == "cross-file-anchors" || entry.Name() == "composed-anchors" {
				opts.Anchors = fyaml.AnchorsGlobal
			}
			first, err := fyaml.Pack(context.Background(), opts)
			if err != nil {
				t.Skip("fixture is not a successful pack: ", err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "out.yml"), first, 0o644); err != nil {
				t.Fatal(err)
			}

			again, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML})
			if err != nil {
				t.Fatalf("re-pack YAML: %v", err)
			}
			if string(again) != string(first) {
				t.Fatalf("kept-as-written output changed when packed again\n--- first ---\n%s--- again ---\n%s", first, again)
			}

			normOpts := fyaml.PackOptions{Dir: input, Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML, NormalizeValues: true, Anchors: opts.Anchors}
			wantNorm, err := fyaml.Pack(context.Background(), normOpts)
			if err != nil {
				t.Fatalf("normalize original: %v", err)
			}
			gotNorm, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML, NormalizeValues: true})
			if err != nil {
				t.Fatalf("normalize output: %v", err)
			}
			if string(gotNorm) != string(wantNorm) {
				t.Fatalf("re-parsed values differ from the input\n--- input ---\n%s--- output ---\n%s", wantNorm, gotNorm)
			}

			jsonOpts := opts
			jsonOpts.Format = fyaml.FormatJSON
			wantJSON, err := fyaml.Pack(context.Background(), jsonOpts)
			if err != nil {
				return // JSON cannot encode every YAML value, such as .inf
			}
			gotJSON, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON})
			if err != nil {
				t.Fatalf("JSON of output: %v", err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("JSON values changed after keeping YAML as written\n--- input ---\n%s--- output ---\n%s", wantJSON, gotJSON)
			}
		})
	}
}

func TestPack_KeepAsWritten_QuoteAndNormalize(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"a.yml":      "plain: hello\nquoted: \"hello\"\nyes: yes\n",
		"dir/no.yml": "flag: no\n",
	})

	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Quote: fyaml.QuoteSingle})
	if err != nil {
		t.Fatal(err)
	}
	want := "dir:\n  'no':\n    flag: no\nplain: hello\nquoted: \"hello\"\nyes: yes\n"
	if string(got) != want {
		t.Fatalf("default quotes\ngot:\n%s\nwant:\n%s", got, want)
	}

	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Quote: fyaml.QuoteSingle, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	want = "dir:\n  'no':\n    flag: 'no'\nplain: hello\nquoted: hello\n'yes': 'yes'\n"
	if string(got) != want {
		t.Fatalf("normalized quotes\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestPack_KeepAsWritten_MergeSpellingAndSort(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":         "16: first\n9: nine\n",
		"@b.yml":         "0x10: second\n\"16\": text\n",
		"nested/one.yml": "1: first\n0x1: last\n",
	})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	// Across files the first spelling stays and the later value wins. Inside one
	// file the later spelling wins. Keys still sort by resolved value, so 9 comes
	// before 16, and the string key "16" follows the numbers.
	for _, piece := range []string{"9: nine\n", "16: second\n", "\"16\": text\n", "nested:\n  one:\n    0x1: last\n"} {
		if !strings.Contains(string(got), piece) {
			t.Fatalf("missing %q in:\n%s", piece, got)
		}
	}
	if strings.Contains(string(got), "0x10:") {
		t.Fatalf("later spelling replaced the first file's key:\n%s", got)
	}
}

func TestPack_KeepAsWritten_InfAndMergeValue(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "inf: .inf\nmerge: <<\n"})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if want := "inf: .inf\nmerge: <<\n"; string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	norm, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "inf: .inf\nmerge: '<<'\n"; string(norm) != want {
		t.Fatalf("normalized got:\n%s\nwant:\n%s", norm, want)
	}
}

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

func packAllOutputs(t *testing.T, dir string) map[string][]string {
	t.Helper()
	warned := map[string][]string{}
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
			_, got := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: mode, Format: format})
			warned[string(mode)+"/"+string(format)] = got
		}
	}
	return warned
}

func TestPack_SameNameFilesWarn(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "three extensions set one key",
			files: map[string]string{
				"d/item.yml":  "from: yml\n",
				"d/item.yaml": "from: yaml\n",
				"d/item.json": `{"from":"json"}`,
			},
			want: []string{`d/item.json, d/item.yaml and d/item.yml all set key "item"; they are merged in that order, later files win`},
		},
		{
			name: "two extensions set one key",
			files: map[string]string{
				"d/item.yml":  "from: yml\n",
				"d/item.yaml": "from: yaml\n",
			},
			want: []string{`d/item.yaml and d/item.yml both set key "item"; they are merged in that order, later files win`},
		},
		{
			name: "json and yml set one key",
			files: map[string]string{
				"d/item.yml":  "from: yml\n",
				"d/item.json": `{"from":"json"}`,
			},
			want: []string{`d/item.json and d/item.yml both set key "item"; they are merged in that order, later files win`},
		},
		{
			name: "@ files merge into the parent map",
			files: map[string]string{
				"d/@a.yml":  "from: yml\n",
				"d/@a.yaml": "from: yaml\n",
			},
			want: []string{"d/@a.yaml and d/@a.yml both merge into the parent map; they are merged in that order, later files win"},
		},
		{
			name: "root-level files merge into the parent map",
			files: map[string]string{
				"item.yml":  "from: yml\n",
				"item.yaml": "from: yaml\n",
			},
			want: []string{"item.yaml and item.yml both merge into the parent map; they are merged in that order, later files win"},
		},
		{
			name: "root @ files merge into the parent map",
			files: map[string]string{
				"@a.yml":  "from: yml\n",
				"@a.yaml": "from: yaml\n",
			},
			want: []string{"@a.yaml and @a.yml both merge into the parent map; they are merged in that order, later files win"},
		},
		{
			name: "different base names do not warn",
			files: map[string]string{
				"d/item.yml":   "a: 1\n",
				"d/other.yaml": "b: 2\n",
			},
		},
		{
			name: "same name in different directories does not warn",
			files: map[string]string{
				"a/item.yml":  "from: a\n",
				"b/item.yaml": "from: b\n",
			},
		},
		{
			name: "one file does not warn",
			files: map[string]string{
				"d/item.yml": "from: yml\n",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			for output, warned := range packAllOutputs(t, dir) {
				if got, want := strings.Join(warned, "\n"), strings.Join(tt.want, "\n"); got != want {
					t.Errorf("%s warnings:\n%s\nwant:\n%s", output, got, want)
				}
			}
			if len(tt.want) > 0 {
				got, _ := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical})
				if !strings.Contains(got, "yml") {
					t.Errorf("later file did not win:\n%s", got)
				}
			}
		})
	}
}

func TestPack_SameNameFilesWarnOnce(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"d/item.yml":  "from: yml\n",
		"d/item.yaml": "from: yaml\n",
		"d/item.json": `{"from":"json"}`,
	})
	want := `d/item.json, d/item.yaml and d/item.yml all set key "item"; they are merged in that order, later files win`
	for output, warned := range packAllOutputs(t, dir) {
		if len(warned) != 1 || warned[0] != want {
			t.Errorf("%s warnings = %q, want one %q", output, warned, want)
		}
	}
}

func TestPack_TagClashWarns(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		wantYAML []string
		wantJSON []string
		keep     string
		drop     string
	}{
		{
			name: "later map tag wins",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "!Bar\nb: 2\n",
			},
			wantYAML: []string{"tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1"},
			wantJSON: []string{
				"tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1",
				"!Bar at @two.yml:1:1 was dropped because JSON has no tags",
			},
			keep: "!Bar",
			drop: "!Foo",
		},
		{
			name: "later key tag wins",
			files: map[string]string{
				"@one.yml": "!A a: 1\n",
				"@two.yml": "!B a: 2\n",
			},
			wantYAML: []string{"tag !A at @one.yml:1:1 is replaced by !B at @two.yml:1:1"},
			wantJSON: []string{
				"tag !A at @one.yml:1:1 is replaced by !B at @two.yml:1:1",
				"!B at @two.yml:1:1 was dropped because JSON has no tags",
			},
			keep: "!B",
			drop: "!A",
		},
		{
			name: "only the later side has a custom tag",
			files: map[string]string{
				"@one.yml": "a: 1\n",
				"@two.yml": "!Bar\nb: 2\n",
			},
			wantJSON: []string{"!Bar at @two.yml:1:1 was dropped because JSON has no tags"},
			keep:     "!Bar",
		},
		{
			name: "only the earlier side has a custom tag",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "b: 2\n",
			},
			wantJSON: []string{"!Foo at @one.yml:1:1 was dropped because JSON has no tags"},
			keep:     "!Foo",
		},
		{
			name: "the same custom tag is not a clash",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "!Foo\nb: 2\n",
			},
			wantJSON: []string{"!Foo at @two.yml:1:1 was dropped because JSON has no tags"},
			keep:     "!Foo",
		},
		{
			name: "core !!map is not a custom tag",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "!!map\nb: 2\n",
			},
			wantJSON: []string{"!Foo at @one.yml:1:1 was dropped because JSON has no tags"},
			keep:     "!Foo",
		},
		{
			name: "later custom tag replaces a core tag without a clash",
			files: map[string]string{
				"@one.yml": "!!map\na: 1\n",
				"@two.yml": "!Foo\nb: 2\n",
			},
			wantJSON: []string{"!Foo at @two.yml:1:1 was dropped because JSON has no tags"},
			keep:     "!Foo",
		},
		{
			name: "shallow replace of a nested map is not a tag clash",
			files: map[string]string{
				"@one.yml": "x: !Foo {a: 1}\n",
				"@two.yml": "x: !Bar {b: 2}\n",
			},
			wantJSON: []string{"!Bar at @two.yml:1:4 was dropped because JSON has no tags"},
			keep:     "!Bar",
			drop:     "!Foo",
		},
		{
			name: "merged nested maps clash in deep merge",
			files: map[string]string{
				"@one.yml": "x: !Foo {a: 1}\n",
				"@two.yml": "x: !Bar {b: 2}\n",
			},
			wantYAML: []string{"tag !Foo at @one.yml:1:4 is replaced by !Bar at @two.yml:1:4"},
			wantJSON: []string{
				"tag !Foo at @one.yml:1:4 is replaced by !Bar at @two.yml:1:4",
				"!Bar at @two.yml:1:4 was dropped because JSON has no tags",
			},
			keep: "!Bar",
			drop: "!Foo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			merge := fyaml.MergeShallow
			if strings.Contains(tt.name, "deep merge") {
				merge = fyaml.MergeDeep
			}
			for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
				yamlOut, yamlWarn := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: mode, Merge: merge})
				if got, want := strings.Join(yamlWarn, "\n"), strings.Join(tt.wantYAML, "\n"); got != want {
					t.Errorf("%s YAML warnings:\n%s\nwant:\n%s", mode, got, want)
				}
				if tt.keep != "" && !strings.Contains(yamlOut, tt.keep) {
					t.Errorf("%s YAML missing %s:\n%s", mode, tt.keep, yamlOut)
				}
				if tt.drop != "" && strings.Contains(yamlOut, tt.drop) {
					t.Errorf("%s YAML still has %s:\n%s", mode, tt.drop, yamlOut)
				}

				_, jsonWarn := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: mode, Format: fyaml.FormatJSON, Merge: merge})
				if got, want := strings.Join(jsonWarn, "\n"), strings.Join(tt.wantJSON, "\n"); got != want {
					t.Errorf("%s JSON warnings:\n%s\nwant:\n%s", mode, got, want)
				}
			}
		})
	}
}

func TestPack_TagClashDoesNotDoubleWarnJSON(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@one.yml": "!Foo\na: 1\n",
		"@two.yml": "!Bar\nb: 2\n",
	})
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		_, warned := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: mode, Format: fyaml.FormatJSON})
		joined := strings.Join(warned, "\n")
		if strings.Count(joined, "!Foo") != 1 {
			t.Errorf("%s JSON mentioned !Foo %d times:\n%s", mode, strings.Count(joined, "!Foo"), joined)
		}
		if strings.Contains(joined, "!Foo at @one.yml:1:1 was dropped because JSON has no tags") {
			t.Errorf("%s JSON also dropped the replaced tag:\n%s", mode, joined)
		}
	}
}

func TestPack_FolderAndFileValueClash(t *testing.T) {
	repro := map[string]string{
		"@a.yml":    "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	}
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`

	for _, opts := range []fyaml.PackOptions{
		{Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML},
		{Mode: fyaml.ModePreserve, Format: fyaml.FormatYAML},
		{Mode: fyaml.ModeCanonical, Format: fyaml.FormatJSON},
		{Mode: fyaml.ModePreserve, Format: fyaml.FormatJSON},
	} {
		dir := createTestDir(t, repro)
		opts.Dir = dir
		_, err := fyaml.Pack(context.Background(), opts)
		if err == nil || err.Error() != want {
			t.Errorf("%+v: error = %v, want %s", opts, err, want)
		}
	}
}

func TestPack_FolderAndFileListClash(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":    "foo:\n  - 1\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func TestPack_FolderAndMapStillMerge(t *testing.T) {
	files := map[string]string{
		"@a.yml":    "foo:\n  from_file: 1\n",
		"foo/x.yml": "from_dir: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"foo:\n  from_file: 1\n  x:\n    from_dir: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"foo:\n  from_file: 1\n  x:\n    from_dir: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"{\n  \"foo\": {\n    \"from_file\": 1,\n    \"x\": {\n      \"from_dir\": 2\n    }\n  }\n}")
}

func TestPack_FileAndFolderWithSameNameStillMerge(t *testing.T) {
	files := map[string]string{
		"entities/foo.yml":   "a: 1\n",
		"entities/foo/x.yml": "y: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"entities:\n  foo:\n    a: 1\n    x:\n      y: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"entities:\n  foo:\n    x:\n      y: 2\n    a: 1\n")
}

func TestPack_FileVsFileLastWinsUnchanged(t *testing.T) {
	files := map[string]string{
		"@a.yml": "foo: 1\n",
		"@b.yml": "foo: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "foo: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false), "foo: 2\n")
}

func TestPack_FolderClashFromAtDirAndRootFile(t *testing.T) {
	atDir := createTestDir(t, map[string]string{
		"@g/@a.yml": "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: atDir})
	want := `key "foo" at @g/@a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("@ directory error = %v, want %s", err, want)
	}

	rootAfter := createTestDir(t, map[string]string{
		"foo/x.yml": "y: 2\n",
		"z.yml":     "foo: 1\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: rootAfter, Mode: fyaml.ModePreserve})
	want = `key "foo" at z.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("root file error = %v, want %s", err, want)
	}

	nested := createTestDir(t, map[string]string{
		"dir/@a.yml":    "foo: 1\n",
		"dir/foo/x.yml": "y: 2\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: nested})
	want = `key "foo" at dir/@a.yml:1:1 is a value, but folder dir/foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("nested error = %v, want %s", err, want)
	}
}

func TestPack_FolderClashAliasAndNull(t *testing.T) {
	alias := createTestDir(t, map[string]string{
		"@a.yml":    "v: &v 1\nfoo: *v\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: alias, Mode: fyaml.ModePreserve, Anchors: fyaml.AnchorsGlobal})
	want := `key "foo" at @a.yml:2:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("alias error = %v, want %s", err, want)
	}

	nullDir := createTestDir(t, map[string]string{
		"@a.yml":    "foo: null\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: nullDir})
	want = `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("null error = %v, want %s", err, want)
	}
}

func TestPack_FolderAndAliasMapStillMerge(t *testing.T) {
	files := map[string]string{
		"@a.yml":    "v: &v {a: 1}\nfoo: *v\n",
		"foo/x.yml": "y: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, true),
		"foo:\n  a: 1\n  x:\n    y: 2\nv:\n  a: 1\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, true),
		"v: &v {a: 1}\nfoo: {a: 1, x: {y: 2}}\n")
	got := packFiles(t, files, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, true)
	assertPack(t, got, "{\n  \"foo\": {\n    \"a\": 1,\n    \"x\": {\n      \"y\": 2\n    }\n  },\n  \"v\": {\n    \"a\": 1\n  }\n}")
}
