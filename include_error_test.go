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
