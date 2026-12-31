package fyaml

import (
	"context"
	"testing"
)

func packIncludeFiles(t *testing.T, files map[string]string, format Format, mode Mode, anchors bool) string {
	t.Helper()
	dir := createTestDir(t, files)
	opts := testOpts(dir, format, true, false, mode, MergeShallow)
	opts.EnableAnchors = anchors
	result, err := Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	return string(result)
}

func assertPacked(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("output mismatch\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

// TestPack_IncludeEmptyFile is the #214 repro on v1. With --enable-includes,
// !include of a file with no YAML document becomes null instead of panicking,
// including when --enable-anchors is set.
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
			for _, mode := range []Mode{ModeCanonical, ModePreserve} {
				prefix := tc.name + "/" + anchorName + "/" + string(mode)
				t.Run(prefix+"/yaml", func(t *testing.T) {
					assertPacked(t, packIncludeFiles(t, files, FormatYAML, mode, anchors), "k: null\n")
				})
				t.Run(prefix+"/json", func(t *testing.T) {
					assertPacked(t, packIncludeFiles(t, files, FormatJSON, mode, anchors), "{\n  \"k\": null\n}")
				})
			}
		}
	}
}
