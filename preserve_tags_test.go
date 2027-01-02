package fyaml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_PreserveKeepsFileAndMergeTags(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		wantPreserve  string
		wantCanonical string
		anchors       bool
	}{
		{
			name: "top-level tag packed under its key",
			files: map[string]string{
				"dir/item.yml": "!Foo\na: 1\n",
			},
			wantPreserve:  "dir:\n  item: !Foo\n    a: 1\n",
			wantCanonical: "dir:\n  item: !Foo\n    a: 1\n",
		},
		{
			name: "later file tags the merged map",
			files: map[string]string{
				"@one.yml": "a: 1\n",
				"@two.yml": "!Bar\nb: 2\n",
			},
			wantPreserve:  "!Bar\na: 1\nb: 2\n",
			wantCanonical: "!Bar\na: 1\nb: 2\n",
		},
		{
			name: "later custom tag wins a clash",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "!Bar\nb: 2\n",
			},
			wantPreserve:  "!Bar\na: 1\nb: 2\n",
			wantCanonical: "!Bar\na: 1\nb: 2\n",
		},
		{
			name: "untagged later file keeps the earlier tag",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "b: 2\n",
			},
			wantPreserve:  "!Foo\na: 1\nb: 2\n",
			wantCanonical: "!Foo\na: 1\nb: 2\n",
		},
		{
			name: "core !!map on a file is not a custom tag",
			files: map[string]string{
				"dir/item.yml": "!!map\na: 1\n",
			},
			wantPreserve:  "dir:\n  item:\n    a: 1\n",
			wantCanonical: "dir:\n  item:\n    a: 1\n",
		},
		{
			name: "later !!map does not remove an earlier custom tag",
			files: map[string]string{
				"@one.yml": "!Foo\na: 1\n",
				"@two.yml": "!!map\nb: 2\n",
			},
			wantPreserve:  "!Foo\na: 1\nb: 2\n",
			wantCanonical: "!Foo\na: 1\nb: 2\n",
		},
		{
			name: "later custom tag replaces !!map",
			files: map[string]string{
				"@one.yml": "!!map\na: 1\n",
				"@two.yml": "!Foo\nb: 2\n",
			},
			wantPreserve:  "!Foo\na: 1\nb: 2\n",
			wantCanonical: "!Foo\na: 1\nb: 2\n",
		},
		{
			name: "root-level file tag goes to the parent map",
			files: map[string]string{
				"root.yml": "!Root\na: 1\n",
			},
			wantPreserve:  "!Root\na: 1\n",
			wantCanonical: "!Root\na: 1\n",
		},
		{
			name: "@ directory file tag packed under its key",
			files: map[string]string{
				"@group/item.yml": "!Foo\na: 1\n",
			},
			wantPreserve:  "item: !Foo\n  a: 1\n",
			wantCanonical: "item: !Foo\n  a: 1\n",
		},
		{
			name: "@ directory later file tags the parent map",
			files: map[string]string{
				"@group/@one.yml": "a: 1\n",
				"@group/@two.yml": "!Bar\nb: 2\n",
			},
			wantPreserve:  "!Bar\na: 1\nb: 2\n",
			wantCanonical: "!Bar\na: 1\nb: 2\n",
		},
		{
			name: "folder map keeps the later file tag",
			files: map[string]string{
				"folder/@one.yml": "a: 1\n",
				"folder/@two.yml": "!Bar\nb: 2\n",
			},
			wantPreserve:  "folder: !Bar\n  a: 1\n  b: 2\n",
			wantCanonical: "folder: !Bar\n  a: 1\n  b: 2\n",
		},
		{
			name: "multi-document later tag wins",
			files: map[string]string{
				"m.yml": "a: 1\n---\n!Bar\nb: 2\n",
			},
			wantPreserve:  "!Bar\na: 1\nb: 2\n",
			wantCanonical: "!Bar\na: 1\nb: 2\n",
		},
		{
			name: "multi-document untagged later document keeps the earlier tag",
			files: map[string]string{
				"m.yml": "!Foo\na: 1\n---\nb: 2\n",
			},
			wantPreserve:  "!Foo\na: 1\nb: 2\n",
			wantCanonical: "!Foo\na: 1\nb: 2\n",
		},
		{
			name: "later custom tag on a merged key wins",
			files: map[string]string{
				"@one.yml": "a: 1\n",
				"@two.yml": "!K a: 2\n",
			},
			wantPreserve:  "!K a: 2\n",
			wantCanonical: "!K a: 2\n",
		},
		{
			name: "untagged later key keeps the earlier key tag",
			files: map[string]string{
				"@one.yml": "!K a: 1\n",
				"@two.yml": "a: 2\n",
			},
			wantPreserve:  "!K a: 2\n",
			wantCanonical: "!K a: 2\n",
		},
		{
			name: "later key tag wins a clash",
			files: map[string]string{
				"@one.yml": "!K a: 1\n",
				"@two.yml": "!L a: 2\n",
			},
			wantPreserve:  "!L a: 2\n",
			wantCanonical: "!L a: 2\n",
		},
		{
			name: "included file keeps the tag on its top-level map",
			files: map[string]string{
				"a.yml":        "x: !include .inc/map.yml\n",
				".inc/map.yml": "!Foo\nb: 1\n",
			},
			wantPreserve:  "x: !Foo\n  b: 1\n",
			wantCanonical: "x: !Foo\n  b: 1\n",
		},
		{
			name: "preserve keeps comments, anchors, aliases and flow style",
			files: map[string]string{
				"item.yml": "!Foo\n# head\na: 1 # line\nb: &x {c: 1}\nd: *x\nflow: {e: 1}\n",
			},
			wantPreserve:  "!Foo\n# head\na: 1 # line\nb: &x {c: 1}\nd: *x\nflow: {e: 1}\n",
			wantCanonical: "!Foo\na: 1\nb:\n  c: 1\nd:\n  c: 1\nflow:\n  e: 1\n",
			anchors:       true,
		},
		{
			name: "short !!set form stays a custom tag",
			files: map[string]string{
				"item.yml": "!Foo\nfeatures: !!set {p: 1, q: 2}\n",
			},
			wantPreserve:  "!Foo\nfeatures: !!set {p: 1, q: 2}\n",
			wantCanonical: "!Foo\nfeatures: !!set\n  p: 1\n  q: 2\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			preserve, warnedPreserve := packWarnings(t, fyaml.PackOptions{
				Dir: dir, Mode: fyaml.ModePreserve, Anchors: anchorsSetting(tt.anchors),
			})
			assertPack(t, preserve, tt.wantPreserve)
			wantWarn := tagClashWarning(tt.name)
			if got, want := strings.Join(warnedPreserve, "\n"), wantWarn; got != want {
				t.Errorf("preserve warnings = %q, want %q", warnedPreserve, wantWarn)
			}

			canonical, warnedCanonical := packWarnings(t, fyaml.PackOptions{
				Dir: dir, Mode: fyaml.ModeCanonical, Anchors: anchorsSetting(tt.anchors),
			})
			assertPack(t, canonical, tt.wantCanonical)
			if got, want := strings.Join(warnedCanonical, "\n"), wantWarn; got != want {
				t.Errorf("canonical warnings = %q, want %q", warnedCanonical, wantWarn)
			}

			assertPack(t, packResolvedPreserve(t, preserve), canonical)
		})
	}
}

func tagClashWarning(name string) string {
	switch name {
	case "later custom tag wins a clash":
		return "tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1"
	case "later key tag wins a clash":
		return "tag !K at @one.yml:1:1 is replaced by !L at @two.yml:1:1"
	default:
		return ""
	}
}

func TestPack_TagClashWarnsAndLaterTagWins(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@one.yml": "!Foo\na: 1\n",
		"@two.yml": "!Bar\nb: 2\n",
	})
	want := "tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1"
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		_, warned := packWarnings(t, fyaml.PackOptions{Dir: dir, Mode: mode})
		if len(warned) != 1 || warned[0] != want {
			t.Errorf("%s clash warnings = %q, want %q", mode, warned, want)
		}
		got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), "!Bar") || strings.Contains(string(got), "!Foo") {
			t.Errorf("%s clash output:\n%s", mode, got)
		}
	}
}
