package fyaml_test

import (
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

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
