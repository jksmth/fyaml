package fyaml

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func issue124Tree(t *testing.T) string {
	t.Helper()
	return createTestDir(t, map[string]string{
		"teamA/@defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"teamA/svc.yml":   "svc:\n  <<: *defaults\n  name: a1\n",
		"teamB/@defs.yml": "defaults: &defaults\n  owner: team-b\n",
		"teamB/svc.yml":   "svc:\n  <<: *defaults\n  name: b1\n",
	})
}

func packScope(t *testing.T, dir string, scope AnchorScope, mode Mode, format Format) (string, error) {
	t.Helper()
	out, err := Pack(context.Background(), PackOptions{
		Dir: dir, Anchors: scope, Mode: mode, Format: format,
	})
	return string(out), err
}

func TestPack_Anchors_Issue124(t *testing.T) {
	dir := issue124Tree(t)

	t.Run("document", func(t *testing.T) {
		_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
		if err == nil {
			t.Fatal("document scope should not share anchors across files")
		}
		if !strings.Contains(err.Error(), `unknown anchor "defaults"`) {
			t.Fatalf("error = %v", err)
		}
		if strings.Contains(err.Error(), "YAML/JSON syntax error") {
			t.Fatalf("document scope kept the syntax prefix: %v", err)
		}
	})

	t.Run("folder", func(t *testing.T) {
		got, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
			t.Fatal(err)
		}
		teamA := doc["teamA"].(map[string]any)["svc"].(map[string]any)["svc"].(map[string]any)
		teamB := doc["teamB"].(map[string]any)["svc"].(map[string]any)["svc"].(map[string]any)
		if teamA["owner"] != "team-a" || teamB["owner"] != "team-b" {
			t.Fatalf("folder scope leaked anchors:\n%s", got)
		}
	})

	t.Run("global", func(t *testing.T) {
		_, err := packScope(t, dir, AnchorsGlobal, ModeCanonical, FormatYAML)
		if err == nil {
			t.Fatal("global scope should reject a duplicate anchor name")
		}
		want := `anchor "defaults" is defined more than once: teamA/@defs.yml:1:11 and teamB/@defs.yml:1:11`
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %s", err, want)
		}
	})
}

func TestPack_Anchors_FolderSameFolderDuplicate(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@a.yml":  "defaults: &defaults\n  owner: a\n",
		"teamA/@b.yml":  "defaults: &defaults\n  owner: b\n",
		"teamA/svc.yml": "svc: *defaults\n",
	})
	_, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err == nil {
		t.Fatal("same-folder duplicate should fail")
	}
	want := `anchor "defaults" is defined more than once: teamA/@a.yml:1:11 and teamA/@b.yml:1:11`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func TestPack_Anchors_FolderNearestAndRoot(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":    "defaults: &defaults\n  owner: root\n",
		"teamA/@defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"teamA/svc.yml":   "svc: *defaults\n",
		"teamB/svc.yml":   "svc: *defaults\n",
	})
	got, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	teamA := doc["teamA"].(map[string]any)["svc"].(map[string]any)["svc"].(map[string]any)
	teamB := doc["teamB"].(map[string]any)["svc"].(map[string]any)["svc"].(map[string]any)
	if teamA["owner"] != "team-a" {
		t.Fatalf("nearest folder anchor lost:\n%s", got)
	}
	if teamB["owner"] != "root" {
		t.Fatalf("root @ anchor not visible:\n%s", got)
	}
}

func TestPack_Anchors_FolderRegularFileStaysDocumentLocal(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"svc.yml":  "svc: *defaults\n",
	})
	_, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err == nil {
		t.Fatal("a regular file's anchor should stay document-local in folder mode")
	}
	want := `unknown anchor "defaults" in svc.yml:1:6: it is defined in defs.yml, which is not an @ file, so it is not shared in folder mode; move it to an @ file or use --anchors global`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %s", err, want)
	}
	if strings.Contains(err.Error(), "YAML/JSON syntax error") || strings.Contains(err.Error(), "Failed to collect anchors") {
		t.Fatalf("folder scope kept the old unknown-anchor path: %v", err)
	}
}

func TestPack_Anchors_MultiDocument(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"f.yml": "a: &x 1\n---\nb: *x\n",
	})
	_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	want := `unknown anchor "x" in f.yml:3:4: it is defined in an earlier document of the same file (f.yml:1:4); use --anchors global`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("document scope error = %v, want %s", err, want)
	}
	got, err := packScope(t, dir, AnchorsGlobal, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "a: 1") || !strings.Contains(got, "b: 1") {
		t.Fatalf("global multi-document pack:\n%s", got)
	}
}

func TestPack_Anchors_Issue209(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		".x.yml": "name: Lint\n",
		"a.yml":  "lint: &lint !include .x.yml\nuse: *lint\n",
		"b.yml":  "steps:\n  - *lint\n",
	})
	for _, scope := range []AnchorScope{AnchorsGlobal} {
		for _, mode := range []Mode{ModeCanonical, ModePreserve} {
			got, err := packScope(t, dir, scope, mode, FormatYAML)
			if err != nil {
				t.Fatalf("%s %s: %v", scope, mode, err)
			}
			if !strings.Contains(got, "name: Lint") {
				t.Fatalf("%s %s output:\n%s", scope, mode, got)
			}
		}
	}

	_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "lint" in b.yml:2:5: it is defined in a.yml; use --anchors global`) {
		t.Fatalf("document scope error = %v", err)
	}

	atDir := createTestDir(t, map[string]string{
		".x.yml":    "name: Lint\n",
		"@defs.yml": "lint: &lint !include .x.yml\n",
		"b.yml":     "steps:\n  - *lint\n",
	})
	got, err := packScope(t, atDir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "name: Lint") {
		t.Fatalf("folder @ include anchor:\n%s", got)
	}
}

func TestPack_Anchors_PreserveFolderReuseReadsBack(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@root.yml":   "defaults: &defaults\n  owner: z\n",
		"m/@defs.yml": "defaults: &defaults\n  owner: m\n",
		"z/use.yml":   "use: *defaults\n",
	})
	got, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "owner: z") {
		t.Fatalf("canonical folder pack:\n%s", got)
	}
	_, err = packScope(t, dir, AnchorsFolder, ModePreserve, FormatYAML)
	if err == nil {
		t.Fatal("preserve should fail when reused names would read back differently")
	}
	if !strings.Contains(err.Error(), `preserve output defines anchor "defaults"`) ||
		!strings.Contains(err.Error(), "would read back differently") {
		t.Fatalf("error = %v", err)
	}

	jsonOut, err := packScope(t, dir, AnchorsFolder, ModePreserve, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(jsonOut, `"owner": "z"`) {
		t.Fatalf("json folder pack:\n%s", jsonOut)
	}
}

func TestYAMLValuesEqual_NormalizedMaps(t *testing.T) {
	if !yamlValuesEqual(map[any]any{"a": []any{1, 2}}, map[string]any{"a": []any{1, 2}}) {
		t.Fatal("normalized maps and lists should compare equal")
	}
}

func TestCheckPreserveReadsBack_EdgeCases(t *testing.T) {
	ctx := context.Background()
	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"})
	opts := PackOptions{Dir: dir}

	if err := checkPreserveReadsBack(ctx, opts, nil, `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	if err := checkPreserveReadsBack(ctx, opts, []byte("a: [\n"), `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	if err := checkPreserveReadsBack(ctx, opts, []byte("a: 1\n"), `"a" at 1:1 and 2:1`); err != nil {
		t.Fatal(err)
	}
	bad := opts
	bad.Dir = filepath.Join(dir, "missing")
	if err := checkPreserveReadsBack(ctx, bad, []byte("a: 1\n"), `"a" at 1:1 and 2:1`); err == nil {
		t.Fatal("canonical pack of a missing directory should fail")
	}
}

func TestPack_Anchors_UnknownValue(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"})
	_, err := Pack(context.Background(), PackOptions{Dir: dir, Anchors: "file"})
	if err == nil {
		t.Fatal("expected invalid anchors")
	}
	if !errors.Is(err, ErrInvalidAnchors) {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), `"file"`) {
		t.Fatalf("error should quote the value: %v", err)
	}
}

func TestPack_Anchors_IncludeDoesNotDuplicatePackedAnchor(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"shared.yml": "v: &b 1\n",
		"a.yml":      "x: !include shared.yml\n",
	})
	got, err := packScope(t, dir, AnchorsGlobal, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "v: 1") {
		t.Fatalf("output:\n%s", got)
	}
}
