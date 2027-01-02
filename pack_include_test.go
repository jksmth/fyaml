package fyaml_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

type captureWarn struct {
	msgs []string
}

func (c *captureWarn) Debugf(string, ...interface{}) {}
func (c *captureWarn) Warnf(format string, args ...interface{}) {
	c.msgs = append(c.msgs, fmt.Sprintf(format, args...))
}

func TestPack_IncludeErrorsHaveLocation(t *testing.T) {
	forms := []struct {
		name string
		body func(path string) string
	}{
		{name: "include", body: func(path string) string { return "x: !include " + path + "\n" }},
		{name: "include-text", body: func(path string) string { return "x: !include-text " + path + "\n" }},
		{name: "directive", body: func(path string) string { return "x: <<include(" + path + ")>>\n" }},
	}

	cases := []struct {
		name   string
		path   string
		setup  func(t *testing.T, dir string)
		reason func(dir string) string
	}{
		{
			name:   "missing relative",
			path:   "nope.txt",
			reason: func(string) string { return "file not found" },
		},
		{
			name:   "missing root path",
			path:   "/scripts/c.yml",
			reason: func(string) string { return "file not found" },
		},
		{
			name: "escape",
			path: "/../x.yml",
			reason: func(dir string) string {
				abs, err := filepath.Abs(dir)
				if err != nil {
					t.Fatal(err)
				}
				return "path is outside the chroot " + abs
			},
		},
		{
			name: "directory",
			path: "dir",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Mkdir(filepath.Join(dir, "dir"), 0700); err != nil {
					t.Fatal(err)
				}
			},
			reason: func(string) string { return "is a directory" },
		},
	}

	for _, form := range forms {
		for _, tc := range cases {
			t.Run(form.name+"/"+tc.name, func(t *testing.T) {
				dir := createTestDir(t, map[string]string{
					"g.yml": form.body(tc.path),
				})
				if tc.setup != nil {
					tc.setup(t, dir)
				}
				log := &captureWarn{}
				_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
					Dir:    dir,
					Logger: log,
				})
				if err == nil {
					t.Fatal("expected include error")
				}
				want := fmt.Sprintf("cannot include %q at g.yml:1:4: %s", tc.path, tc.reason(dir))
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error = %v, want substring %q", err, want)
				}
				if !strings.Contains(err.Error(), "failed to process includes in document 1 of ") {
					t.Fatalf("error = %v, want the existing include wrapper", err)
				}
				if strings.Contains(err.Error(), "openat") {
					t.Fatalf("error leaked openat text: %v", err)
				}
				for _, msg := range log.msgs {
					if strings.Contains(msg, "Failed to collect anchors") {
						t.Fatalf("include failure warned about anchors: %v", log.msgs)
					}
				}
			})
		}
	}
}

func TestPack_NestedIncludeErrorNamesIncludedFile(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"g.yml":      "x: !include nested.yml\n",
		"nested.yml": "y: !include missing.yml\n",
	})
	log := &captureWarn{}
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Logger: log})
	if err == nil {
		t.Fatal("expected include error")
	}
	want := `cannot include "missing.yml" at nested.yml:1:4: file not found`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
	for _, msg := range log.msgs {
		if strings.Contains(msg, "Failed to collect anchors") {
			t.Fatalf("include failure warned about anchors: %v", log.msgs)
		}
	}
}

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

func TestPack_ChrootRootIncludeFromDeepFile(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"scripts/a.sh":              "echo from-root\n",
		"scripts/a.yml":             "from: root\n",
		"nested/deep/text.yml":      "run: !include-text /scripts/a.sh\n",
		"nested/deep/directive.yml": "run: <<include(/scripts/a.sh)>>\n",
		"nested/deep/yaml.yml":      "cfg: !include /scripts/a.yml\n",
		"nested/deep/relative.yml":  "run: !include-text ../../scripts/a.sh\n",
	})

	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	out := string(got)
	for _, want := range []string{"echo from-root", "from: root"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output = %s, want substring %q", out, want)
		}
	}
	if strings.Count(out, "echo from-root") < 3 {
		t.Fatalf("output = %s, want the deep !include-text, <<include()>>, and relative includes", out)
	}
}

func TestPack_ChrootRootIncludeSharedAcrossConfigs(t *testing.T) {
	root := createTestDir(t, map[string]string{
		"scripts/a.sh":    "echo shared-root\n",
		"scripts/a.yml":   "from: shared\n",
		"config1/app.yml": "run: !include-text /scripts/a.sh\ncfg: !include /scripts/a.yml\n",
		"config2/app.yml": "run: <<include(/scripts/a.sh)>>\n",
	})

	for _, dir := range []string{"config1", "config2"} {
		t.Run(dir, func(t *testing.T) {
			got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:    filepath.Join(root, dir),
				Chroot: root,
				Mode:   fyaml.ModePreserve,
			})
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if !strings.Contains(string(got), "echo shared-root") {
				t.Fatalf("%s output = %s, want shared script", dir, got)
			}
		})
	}

	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
		Dir:    filepath.Join(root, "config1"),
		Chroot: root,
		Mode:   fyaml.ModePreserve,
	})
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if !strings.Contains(string(got), "from: shared") {
		t.Fatalf("config1 output = %s, want shared yaml", got)
	}
}

func TestPack_ChrootRootIncludeEscape(t *testing.T) {
	root := t.TempDir()
	pack := filepath.Join(root, "pack")
	if err := os.Mkdir(pack, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside.yml"), []byte("leaked: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}

	forms := []struct {
		name string
		body string
	}{
		{name: "include", body: "x: !include /../outside.yml\n"},
		{name: "include-text", body: "x: !include-text /../outside.yml\n"},
		{name: "directive", body: "x: <<include(/../outside.yml)>>\n"},
	}
	for _, tt := range forms {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(pack, "app.yml"), []byte(tt.body), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: pack})
			if err == nil {
				t.Fatal("expected chroot escape error")
			}
			if !strings.Contains(err.Error(), `cannot include "/../outside.yml"`) || !strings.Contains(err.Error(), "path is outside the chroot") {
				t.Fatalf("error = %v, want chroot escape", err)
			}
		})
	}
}
