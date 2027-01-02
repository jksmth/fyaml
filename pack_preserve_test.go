package fyaml_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
	"go.yaml.in/yaml/v4"
)

func TestPack_PreserveRejectsDuplicateKeys(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "top-level duplicate",
			files: map[string]string{"x.yml": "a: 1\na: 2\nb: 3\n"},
			want:  `mapping key "a" already defined at line 1`,
		},
		{
			name:  "nested duplicate",
			files: map[string]string{"x.yml": "outer:\n  a: 1\n  a: 2\n"},
			want:  `mapping key "a" already defined at line 2`,
		},
		{
			name:  "same text",
			files: map[string]string{"x.yml": "1: a\n\"1\": b\n"},
			want:  `mapping key "1" already defined at line 1`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
				_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve, Format: format})
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("preserve %s error = %v, want %q", format, err, tt.want)
				}
				_, canonErr := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical, Format: format})
				if canonErr == nil || !strings.Contains(canonErr.Error(), tt.want) {
					t.Fatalf("canonical %s error = %v, want %q", format, canonErr, tt.want)
				}
			}
		})
	}
}

func TestPack_PreserveDuplicateKeysMatchDefaultIdentity(t *testing.T) {
	dir := createTestDir(t, map[string]string{"x.yml": "1: a\n0x1: b\n"})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatalf("1 and 0x1 should stay one key in preserve mode: %v", err)
	}
	if strings.TrimSpace(string(got)) != "1: b" {
		t.Fatalf("preserve = %q, want later value", got)
	}

	dir = createTestDir(t, map[string]string{
		"a.yml": "a: 1\n",
		"b.yml": "a: 2\n",
	})
	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "a: 2" {
		t.Fatalf("cross-file key = %q, want later file to win", got)
	}
}

func TestPack_PreserveKeysByTypeAndValue(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		yamlVersion   fyaml.YAMLVersion
		wantPreserve  string
		wantCanonical string
		skipRepack    bool
	}{
		{
			name: "int and quoted string stay apart",
			files: map[string]string{
				"a.yml": "1: one\n",
				"b.yml": "\"1\": quoted\n",
			},
			wantPreserve:  "1: one\n\"1\": quoted\n",
			wantCanonical: "1: one\n\"1\": quoted\n",
			skipRepack:    true, // canonical rejects 1 and "1" in one file
		},
		{
			name: "decimal and hex ints are one key",
			files: map[string]string{
				"a.yml": "1: one\n",
				"b.yml": "0x1: hex\n",
			},
			wantPreserve:  "1: hex\n",
			wantCanonical: "1: hex\n",
		},
		{
			name: "hex spelling stays when it is written first",
			files: map[string]string{
				"a.yml": "0x1: hex\n",
				"b.yml": "1: one\n",
			},
			wantPreserve:  "0x1: one\n",
			wantCanonical: "0x1: one\n",
		},
		{
			name: "yes and true are one key under YAML 1.1",
			files: map[string]string{
				"a.yml": "yes: from-yes\n",
				"b.yml": "true: from-true\n",
			},
			yamlVersion:   fyaml.YAMLVersion11,
			wantPreserve:  "true: from-true\n",
			wantCanonical: "true: from-true\n",
		},
		{
			name: "yes and true stay apart under YAML 1.2",
			files: map[string]string{
				"a.yml": "yes: from-yes\n",
				"b.yml": "true: from-true\n",
			},
			yamlVersion:   fyaml.YAMLVersion12,
			wantPreserve:  "yes: from-yes\ntrue: from-true\n",
			wantCanonical: "true: from-true\nyes: from-yes\n",
		},
		{
			name: "int and float stay apart",
			files: map[string]string{
				"a.yml": "1: int\n",
				"b.yml": "1.0: float\n",
			},
			wantPreserve:  "1: int\n1.0: float\n",
			wantCanonical: "1: int\n1.0: float\n",
		},
		{
			name: "custom tag does not make another key",
			files: map[string]string{
				"a.yml": "!x a: tagged\n",
				"b.yml": "a: plain\n",
			},
			wantPreserve:  "!x a: plain\n",
			wantCanonical: "!x a: plain\n",
		},
		{
			name: "documents in one file use the same key identity",
			files: map[string]string{
				"a.yml": "1: one\n---\n\"1\": quoted\n",
			},
			wantPreserve:  "1: one\n\"1\": quoted\n",
			wantCanonical: "1: one\n\"1\": quoted\n",
			skipRepack:    true, // canonical rejects 1 and "1" in one file
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			preserve, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:         dir,
				Mode:        fyaml.ModePreserve,
				YAMLVersion: tt.yamlVersion,
			})
			if err != nil {
				t.Fatalf("preserve pack: %v", err)
			}
			assertPack(t, string(preserve), tt.wantPreserve)

			canonical, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:         dir,
				Mode:        fyaml.ModeCanonical,
				YAMLVersion: tt.yamlVersion,
			})
			if err != nil {
				t.Fatalf("canonical pack: %v", err)
			}
			assertPack(t, string(canonical), tt.wantCanonical)
			assertSameResolvedMap(t, string(preserve), string(canonical))
			if !tt.skipRepack {
				assertPack(t, packResolvedPreserve(t, string(preserve)), string(canonical))
			}
		})
	}
}

func assertSameResolvedMap(t *testing.T, preserve, canonical string) {
	t.Helper()
	got := topLevelResolved(t, preserve)
	want := topLevelResolved(t, canonical)
	if len(got) != len(want) {
		t.Fatalf("preserve resolved keys %v, canonical %v", keysOf(got), keysOf(want))
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("preserve resolved %q = %q, canonical %q\npreserve:\n%s\ncanonical:\n%s", key, got[key], value, preserve, canonical)
		}
	}
}

func topLevelResolved(t *testing.T, doc string) map[string]string {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(doc), &n); err != nil {
		t.Fatalf("load YAML: %v\n%s", err, doc)
	}
	if len(n.Content) == 0 || n.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("expected a mapping:\n%s", doc)
	}
	out := map[string]string{}
	m := n.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		out[key.ShortTag()+"\x00"+resolvedKeyText(key)] = val.ShortTag() + "\x00" + val.Value
	}
	return out
}

func resolvedKeyText(key *yaml.Node) string {
	var v any
	if err := key.Load(&v); err != nil {
		return key.Value
	}
	return fmt.Sprintf("%T:%v", v, v)
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func TestPack_JSONIntAndStringKeysStillError(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"a.yml": "1: one\n",
		"b.yml": "\"1\": quoted\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON})
	if err == nil {
		t.Fatal("canonical JSON should still reject keys 1 and \"1\"")
	}
}

func TestPack_PreserveKeepsEveryMerge(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {a: 1}\nc: 3\n",
		"m/@two.yml": "<<: {b: 2}\nd: 4\n",
	}
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	wantPreserve := "m:\n  <<: [{b: 2}, {a: 1}]\n  c: 3\n  d: 4\n"
	assertPack(t, preserve, wantPreserve)
	assertPack(t, canonical, "m:\n  a: 1\n  b: 2\n  c: 3\n  d: 4\n")
	assertPack(t, packResolvedPreserve(t, preserve), canonical)

	jsonCanonical := packFiles(t, files, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	jsonPreserve := packFiles(t, files, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, jsonPreserve, jsonCanonical)
}

func TestPack_PreserveMergeAliases(t *testing.T) {
	files := map[string]string{
		"@defs.yml":  "one: &one {a: 1}\ntwo: &two {b: 2}\n",
		"m/@one.yml": "<<: *one\nc: 3\n",
		"m/@two.yml": "<<: *two\nd: 4\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, true)
	if !strings.Contains(preserve, "<<: [*two, *one]") {
		t.Fatalf("preserve should keep both aliases in later-first order:\n%s", preserve)
	}
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, true)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeFlattensList(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: [{a: 1}, {b: 2}]\nc: 3\n",
		"m/@two.yml": "<<: {d: 4}\ne: 5\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: [{d: 4}, {a: 1}, {b: 2}]\n  c: 3\n  e: 5\n")
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeThreeFiles(t *testing.T) {
	files := map[string]string{
		"m/@a.yml": "<<: {a: 1}\nw: 1\n",
		"m/@b.yml": "<<: {b: 2}\nx: 2\n",
		"m/@c.yml": "<<: {c: 3}\ny: 3\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: [{c: 3}, {b: 2}, {a: 1}]\n  w: 1\n  x: 2\n  y: 3\n")
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveSingleMergeUnchanged(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {a: 1}\nc: 3\n",
		"m/@two.yml": "d: 4\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: {a: 1}\n  c: 3\n  d: 4\n")
}

func TestPack_PreserveMergeConflict(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: two}\nd: 4\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	want := `key "b" merged by << at m/@two.yml:1:1 cannot override the key written at m/@one.yml:1:1 in preserve mode; use canonical mode`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}

	canonical, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	assertPack(t, string(canonical), "m:\n  b: two\n  c: 3\n  d: 4\n")
}

func TestPack_PreserveMergeReverseNoError(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {b: one}\nc: 3\n",
		"m/@two.yml": "b: two\nd: 4\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: {b: one}\n  c: 3\n  b: two\n  d: 4\n")
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeLaterExplicitNoError(t *testing.T) {
	files := map[string]string{
		"m/@a.yml": "b: one\nc: 3\n",
		"m/@b.yml": "<<: {b: two}\nd: 4\n",
		"m/@c.yml": "b: three\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeSameValueNoError(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: one}\nd: 4\n",
	}
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func packResolvedPreserve(t *testing.T, preserve string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "packed.yml")
	if err := os.WriteFile(path, []byte(preserve), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical, Anchors: fyaml.AnchorsGlobal})
	if err != nil {
		t.Fatalf("canonical pack of preserve output: %v", err)
	}
	return string(got)
}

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

func TestPack_CanonicalKeepsEveryDocumentMerge(t *testing.T) {
	files := map[string]string{
		"m.yml": "<<: {a: 1}\nc: 3\n---\n<<: {b: 2}\nd: 4\n",
	}
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, canonical, "a: 1\nb: 2\nc: 3\nd: 4\n")

	jsonOut := packFiles(t, files, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, jsonOut, "{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n  \"d\": 4\n}")

	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "<<: [{b: 2}, {a: 1}]\nc: 3\nd: 4\n")
	assertPack(t, packResolvedPreserve(t, preserve), canonical)

	jsonPreserve := packFiles(t, files, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, jsonPreserve, jsonOut)
}

func TestPack_CanonicalDocumentMergeThreeDocuments(t *testing.T) {
	files := map[string]string{
		"m.yml": "<<: {a: 1}\nw: 1\n---\n<<: {b: 2}\nx: 2\n---\n<<: {c: 3}\ny: 3\n",
	}
	canonical := packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false)
	assertPack(t, canonical, "a: 1\nb: 2\nc: 3\nw: 1\nx: 2\ny: 3\n")
	assertPack(t, packFiles(t, files, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n  \"w\": 1,\n  \"x\": 2,\n  \"y\": 3\n}")

	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	assertPack(t, preserve, "<<: [{c: 3}, {b: 2}, {a: 1}]\nw: 1\nx: 2\ny: 3\n")
}

func TestPack_CanonicalDocumentMergeLaterWins(t *testing.T) {
	laterExplicit := map[string]string{
		"m.yml": "<<: {b: one}\nc: 3\n---\nb: two\nd: 4\n",
	}
	assertPack(t, packFiles(t, laterExplicit, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
	assertPack(t, packFiles(t, laterExplicit, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"<<: {b: one}\nc: 3\nb: two\nd: 4\n")

	laterMerge := map[string]string{
		"m.yml": "b: one\nc: 3\n---\n<<: {b: two}\nd: 4\n",
	}
	assertPack(t, packFiles(t, laterMerge, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
	assertPack(t, packFiles(t, laterMerge, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"{\n  \"b\": \"two\",\n  \"c\": 3,\n  \"d\": 4\n}")

	twoFiles := map[string]string{
		"@one.yml": "b: one\nc: 3\n",
		"@two.yml": "<<: {b: two}\nd: 4\n",
	}
	assertPack(t, packFiles(t, twoFiles, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
}

func TestPack_CanonicalDocumentMergeWarningsAndAliases(t *testing.T) {
	_, warned := packWarnings(t, fyaml.PackOptions{
		Dir: createTestDir(t, map[string]string{
			"m.yml": "<<: !T {a: 1}\nc: 3\n---\n<<: !U {b: 2}\nd: 4\n",
		}),
	})
	want := []string{
		"!T at m.yml:1:5 was dropped because << copies only the entries of a map",
		"!U at m.yml:4:5 was dropped because << copies only the entries of a map",
	}
	if got := strings.Join(warned, "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("warnings:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}

	aliases := map[string]string{
		"m.yml": "x: &x {a: 1}\n---\n<<: *x\nb: 2\n",
	}
	assertPack(t, packFiles(t, aliases, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, true),
		"a: 1\nb: 2\nx:\n  a: 1\n")

	dir := createTestDir(t, aliases)
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Anchors: fyaml.AnchorsDocument})
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "x" in m.yml:3:5: it is defined in an earlier document of the same file (m.yml:1:4); use --anchors file`) {
		t.Fatalf("alias scope changed without shared anchors: %v", err)
	}
}
