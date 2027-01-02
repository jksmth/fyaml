package fyaml_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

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
