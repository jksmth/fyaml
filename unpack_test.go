package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempYAML(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp YAML %s: %v", p, err)
	}
	return p
}

func TestUnpack_DefaultTopLevelAndReordering(t *testing.T) {
	input := `name: CI
on:
  push:
    branches:
      - main
permissions:
  contents: read
  packages: write
jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - run: golangci-lint run
  test:
    runs-on: ubuntu-latest
    needs:
      - lint
    steps:
      - run: go test ./...
  build:
    runs-on: ubuntu-latest
    needs:
      - test
    steps:
      - run: go build .
`
	inFile := writeTempYAML(t, "ci.yml", input)
	outDir := filepath.Join(t.TempDir(), "workflow")

	res, err := Unpack(context.Background(), UnpackOptions{
		File: inFile,
		Dir:  outDir,
	})
	if err != nil {
		t.Fatalf("Unpack() error = %v", err)
	}

	wantFiles := []string{
		"@.yml",
		"jobs/build.yml",
		"jobs/lint.yml",
		"jobs/test.yml",
		"on/push.yml",
	}
	if strings.Join(res.Files, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("Files = %v, want %v", res.Files, wantFiles)
	}

	// permissions has only scalar children so it stays in @.yml.
	atBytes, err := os.ReadFile(filepath.Join(outDir, "@.yml"))
	if err != nil {
		t.Fatalf("read @.yml: %v", err)
	}
	if !strings.Contains(string(atBytes), "permissions:") || !strings.Contains(string(atBytes), "name: CI") {
		t.Fatalf("expected name and permissions in @.yml, got:\n%s", atBytes)
	}

	// Both root (jobs before on) and jobs (lint, test, build -> build, lint, test) were reordered.
	if len(res.Reordered) != 2 {
		t.Fatalf("expected 2 reordered entries, got %v", res.Reordered)
	}
	if !strings.Contains(res.Summary, "jobs: keys will be packed alphabetically") {
		t.Fatalf("expected reordering note in summary, got:\n%s", res.Summary)
	}

	// Verify pack back in canonical mode matches input identically.
	packedCanon, err := Pack(context.Background(), PackOptions{
		Dir:  outDir,
		Mode: ModeCanonical,
	})
	if err != nil {
		t.Fatalf("Pack(canonical) error = %v", err)
	}
	origDir := createTestDir(t, map[string]string{"ci.yml": input})
	origCanon, err := Pack(context.Background(), PackOptions{
		Dir:  origDir,
		Mode: ModeCanonical,
	})
	if err != nil {
		t.Fatalf("Pack(orig canonical) error = %v", err)
	}
	if string(packedCanon) != string(origCanon) {
		t.Fatalf("canonical mismatch:\ngot:\n%s\nwant:\n%s", packedCanon, origCanon)
	}
}

func TestUnpack_SplitExactWildcardAndQuotedKeys(t *testing.T) {
	t.Run("split jobs only preserves root key order", func(t *testing.T) {
		input := `name: CI
on:
  push:
    branches:
      - main
jobs:
  build:
    runs-on: ubuntu-latest
  test:
    runs-on: ubuntu-latest
`
		inFile := writeTempYAML(t, "ci.yaml", input)
		outDir := filepath.Join(t.TempDir(), "out")

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir,
			Split: []string{"jobs"},
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		// .yaml extension preserved from input.
		want := []string{"@.yaml", "jobs/build.yaml", "jobs/test.yaml"}
		if strings.Join(res.Files, ",") != strings.Join(want, ",") {
			t.Fatalf("Files = %v, want %v", res.Files, want)
		}
		if len(res.Reordered) != 0 {
			t.Fatalf("expected zero reorderings, got %v", res.Reordered)
		}
	})

	t.Run("split services.*.environment targets environment under each service", func(t *testing.T) {
		input := `services:
  web:
    image: nginx
    environment:
      PORT: "8080"
      ENV: prod
  redis:
    image: redis:7
`
		inFile := writeTempYAML(t, "compose.yml", input)
		outDir := filepath.Join(t.TempDir(), "compose")

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir,
			Split: []string{"services.*.environment"},
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		want := []string{
			"services/redis.yml",
			"services/web/@.yml",
			"services/web/environment.yml",
		}
		if strings.Join(res.Files, ",") != strings.Join(want, ",") {
			t.Fatalf("Files = %v, want %v", res.Files, want)
		}
	})

	t.Run("split jobs.* splits inside each job", func(t *testing.T) {
		input := `jobs:
  build:
    runs-on: ubuntu-latest
    env:
      CGO_ENABLED: "0"
    strategy:
      matrix:
        go:
          - "1.25"
`
		inFile := writeTempYAML(t, "ci.yml", input)
		outDir := filepath.Join(t.TempDir(), "wf")

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir,
			Split: []string{"jobs.*"},
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		want := []string{
			"jobs/build/@.yml",
			"jobs/build/env.yml",
			"jobs/build/strategy.yml",
		}
		if strings.Join(res.Files, ",") != strings.Join(want, ",") {
			t.Fatalf("Files = %v, want %v", res.Files, want)
		}
	})

	t.Run("quoted key containing dot", func(t *testing.T) {
		input := `config:
  app.yaml:
    port: 8080
  other:
    enabled: true
`
		inFile := writeTempYAML(t, "cfg.yml", input)
		outDir := filepath.Join(t.TempDir(), "cfg")

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir,
			Split: []string{`config["app.yaml"]`},
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		want := []string{"config/@.yml", "config/app.yaml.yml"}
		if strings.Join(res.Files, ",") != strings.Join(want, ",") {
			t.Fatalf("Files = %v, want %v", res.Files, want)
		}
	})
}

func TestUnpack_AnchorsAndHelmMaps(t *testing.T) {
	t.Run("anchored value stays in parent @ and cross-file alias sets NeedsEnableAnchors", func(t *testing.T) {
		input := `permissions: &default_permissions
  contents: read
jobs:
  build:
    permissions: *default_permissions
    runs-on: ubuntu-latest
`
		inFile := writeTempYAML(t, "ci.yml", input)
		outDir := filepath.Join(t.TempDir(), "wf")

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir,
			Split: []string{"jobs"},
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		if !res.NeedsEnableAnchors {
			t.Fatal("expected NeedsEnableAnchors to be true")
		}
		if !strings.Contains(res.Summary, "--enable-anchors") {
			t.Fatalf("expected --enable-anchors hint in summary:\n%s", res.Summary)
		}

		// Also verify anchored map is kept even if targeted by --split.
		outDir2 := filepath.Join(t.TempDir(), "wf2")
		res2, err := Unpack(context.Background(), UnpackOptions{
			File:  inFile,
			Dir:   outDir2,
			Split: []string{"permissions", "jobs"},
		})
		if err != nil {
			t.Fatalf("Unpack() with anchored split error = %v", err)
		}
		foundAnchoredKept := false
		for _, k := range res2.Kept {
			if k.Path == "permissions" && strings.Contains(k.Reason, "anchored") {
				foundAnchoredKept = true
			}
		}
		if !foundAnchoredKept {
			t.Fatalf("expected permissions to be kept as anchored value, kept=%+v", res2.Kept)
		}
	})

	t.Run("helm ingress style map stays whole", func(t *testing.T) {
		input := `replicaCount: 2
ingress:
  enabled: true
  annotations: {}
  hosts:
    - host: example.local
  tls: []
`
		inFile := writeTempYAML(t, "values.yaml", input)
		outDir := filepath.Join(t.TempDir(), "chart")

		res, err := Unpack(context.Background(), UnpackOptions{
			File: inFile,
			Dir:  outDir,
		})
		if err != nil {
			t.Fatalf("Unpack() error = %v", err)
		}
		if len(res.Files) != 1 || res.Files[0] != "@.yaml" {
			t.Fatalf("expected only @.yaml, got %v", res.Files)
		}
	})
}

func TestUnpack_ErrorsAndGuards(t *testing.T) {
	validFile := writeTempYAML(t, "in.yml", "a:\n  b:\n    c: 1\n")

	t.Run("list bracket syntax rejected with v2 error", func(t *testing.T) {
		for _, expr := range []string{"items[]", "groups[name]", "rules[labels.severity]"} {
			_, err := Unpack(context.Background(), UnpackOptions{
				File:  validFile,
				Dir:   filepath.Join(t.TempDir(), "out"),
				Split: []string{expr},
			})
			if !errors.Is(err, ErrListSplittingUnsupported) {
				t.Errorf("Split(%q) err = %v, want ErrListSplittingUnsupported", expr, err)
			}
		}
	})

	t.Run("invalid split syntax rejected", func(t *testing.T) {
		for _, expr := range []string{"", ".a", "a.", "a..b", "**", "*foo", `a["unclosed`} {
			_, err := Unpack(context.Background(), UnpackOptions{
				File:  validFile,
				Dir:   filepath.Join(t.TempDir(), "out"),
				Split: []string{expr},
			})
			if !errors.Is(err, ErrInvalidSplitPath) {
				t.Errorf("Split(%q) err = %v, want ErrInvalidSplitPath", expr, err)
			}
		}
	})

	t.Run("top-level list rejected", func(t *testing.T) {
		listFile := writeTempYAML(t, "list.yml", "- one\n- two\n")
		_, err := Unpack(context.Background(), UnpackOptions{
			File: listFile,
			Dir:  filepath.Join(t.TempDir(), "out"),
		})
		if err == nil {
			t.Fatal("expected error for top-level list")
		}
	})

	t.Run("multi-document rejected", func(t *testing.T) {
		multiFile := writeTempYAML(t, "multi.yml", "a: 1\n---\nb: 2\n")
		_, err := Unpack(context.Background(), UnpackOptions{
			File: multiFile,
			Dir:  filepath.Join(t.TempDir(), "out"),
		})
		if err == nil {
			t.Fatal("expected error for multi-document YAML")
		}
	})

	t.Run("non-empty destination refused unless force", func(t *testing.T) {
		outDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(outDir, "existing.txt"), []byte("hi"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Unpack(context.Background(), UnpackOptions{
			File: validFile,
			Dir:  outDir,
		})
		if !errors.Is(err, ErrDestinationNotEmpty) {
			t.Fatalf("err = %v, want ErrDestinationNotEmpty", err)
		}

		res, err := Unpack(context.Background(), UnpackOptions{
			File:  validFile,
			Dir:   outDir,
			Force: true,
		})
		if err != nil {
			t.Fatalf("Unpack with Force=true error = %v", err)
		}
		if len(res.Files) == 0 {
			t.Fatal("expected files written with Force=true")
		}
	})

	t.Run("dry-run writes nothing", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "dry")
		res, err := Unpack(context.Background(), UnpackOptions{
			File:   validFile,
			Dir:    outDir,
			DryRun: true,
		})
		if err != nil {
			t.Fatalf("Unpack(DryRun) error = %v", err)
		}
		if len(res.Files) == 0 {
			t.Fatal("expected planned files in DryRun")
		}
		if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected DryRun not to create %s", outDir)
		}
	})
}

func TestUnpack_RoundTripTestdataAtFilesPreserve(t *testing.T) {
	inFile := filepath.Join("testdata", "at-files", "expected-preserve.yml")
	expectedBytes, err := os.ReadFile(inFile)
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "unpacked")

	res, err := Unpack(context.Background(), UnpackOptions{
		File: inFile,
		Dir:  outDir,
	})
	if err != nil {
		t.Fatalf("Unpack() error = %v", err)
	}
	if len(res.Reordered) != 0 {
		t.Fatalf("expected no reordering, got %v", res.Reordered)
	}

	packed, err := Pack(context.Background(), PackOptions{
		Dir:  outDir,
		Mode: ModePreserve,
	})
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if err := Check(packed, expectedBytes, CheckOptions{Format: FormatYAML}); err != nil {
		t.Fatalf("Check mismatch:\ngot:\n%s\nwant:\n%s", packed, expectedBytes)
	}
}
