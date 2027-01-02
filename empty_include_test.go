package fyaml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

// TestPack_EmptyPackedFiles documents pack-tree handling of files with no YAML
// document: empty, whitespace-only, and comment-only files are skipped. An
// explicit null document is rejected because packed files must be maps.
func TestPack_EmptyPackedFiles(t *testing.T) {
	files := map[string]string{
		"keep.yml":    "keep: 1\n",
		"empty.yml":   "",
		"ws.yml":      "  \n\t\n",
		"comment.yml": "# only a comment\n",
	}
	for _, anchors := range []bool{false, true} {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			prefix := string(mode)
			if anchors {
				prefix += "/anchors"
			}
			t.Run(prefix+"/yaml", func(t *testing.T) {
				assertPack(t, packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, true, anchors), "keep: 1\n")
			})
			t.Run(prefix+"/json", func(t *testing.T) {
				assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, true, anchors), "{\n  \"keep\": 1\n}")
			})
		}
	}

	dir := createTestDir(t, map[string]string{"null.yml": "null\n"})
	_, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, true, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err == nil {
		t.Fatal("Pack() of an explicit null document succeeded, want a non-map error")
	}
	if !strings.Contains(err.Error(), "expected map") {
		t.Fatalf("Pack() error = %v, want expected map", err)
	}
}

// TestPack_IncludeEmptyFile is the #214 repro. !include of a file with no YAML
// document becomes null. The empty file is also packed and skipped, matching
// pack-tree handling of empty, whitespace-only, and comment-only files.
func TestPack_IncludeEmptyFile(t *testing.T) {
	cases := []struct {
		name    string
		include string
		body    string
	}{
		{name: "empty", include: "empty.yml", body: ""},
		{name: "whitespace", include: "ws.yml", body: "  \n"},
		{name: "comment", include: "comment.yml", body: "# only a comment\n"},
		{name: "explicit null", include: ".null.yml", body: "null\n"},
		{name: "empty document", include: ".dash.yml", body: "---\n"},
	}

	for _, tc := range cases {
		files := map[string]string{
			"a.yml":    "k: !include " + tc.include + "\n",
			tc.include: tc.body,
		}
		for _, anchors := range []bool{false, true} {
			anchorName := "anchors-off"
			if anchors {
				anchorName = "anchors-on"
			}
			for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
				prefix := tc.name + "/" + anchorName + "/" + string(mode)
				t.Run(prefix+"/yaml", func(t *testing.T) {
					assertPack(t, packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, true, anchors), "k: null\n")
				})
				t.Run(prefix+"/json", func(t *testing.T) {
					assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, true, anchors), "{\n  \"k\": null\n}")
				})
			}
		}
	}
}

func TestPack_IncludeTextEmptyFile(t *testing.T) {
	files := map[string]string{
		"a.yml":     "k: !include-text empty.txt\n",
		"empty.txt": "",
	}
	directive := map[string]string{
		"a.yml":     "k: <<include(empty.txt)>>\n",
		"empty.txt": "",
	}
	for _, anchors := range []bool{false, true} {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			prefix := string(mode)
			if anchors {
				prefix += "/anchors"
			}
			t.Run(prefix+"/include-text-yaml", func(t *testing.T) {
				want := "k:\n"
				assertPack(t, packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, true, anchors), want)
			})
			t.Run(prefix+"/include-text-json", func(t *testing.T) {
				assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, true, anchors), "{\n  \"k\": null\n}")
			})
			t.Run(prefix+"/directive-yaml", func(t *testing.T) {
				assertPack(t, packFiles(t, directive, fyaml.FormatYAML, mode, fyaml.MergeShallow, true, anchors), "k: ''\n")
			})
			t.Run(prefix+"/directive-json", func(t *testing.T) {
				assertPack(t, packFiles(t, directive, fyaml.FormatJSON, mode, fyaml.MergeShallow, true, anchors), "{\n  \"k\": \"\"\n}")
			})
		}
	}
}
