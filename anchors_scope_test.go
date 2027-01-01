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

func packedOwner(t *testing.T, got, team string) string {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	svc := doc[team].(map[string]any)["svc"].(map[string]any)["svc"].(map[string]any)
	owner, _ := svc["owner"].(string)
	return owner
}

func TestPack_Anchors_Issue124(t *testing.T) {
	dir := issue124Tree(t)

	for _, scope := range []AnchorScope{AnchorsDocument, AnchorsFile} {
		t.Run(string(scope), func(t *testing.T) {
			_, err := packScope(t, dir, scope, ModeCanonical, FormatYAML)
			if err == nil {
				t.Fatalf("%s scope should not share anchors across files", scope)
			}
			if !strings.Contains(err.Error(), `unknown anchor "defaults"`) {
				t.Fatalf("error = %v", err)
			}
			if strings.Contains(err.Error(), "YAML/JSON syntax error") {
				t.Fatalf("%s scope kept the syntax prefix: %v", scope, err)
			}
		})
	}

	// teamA/svc.yml and teamA/@defs.yml are in the same folder, so folder and
	// global both see teamA's definition first. The same is true for teamB.
	for _, scope := range []AnchorScope{AnchorsFolder, AnchorsGlobal, ""} {
		name := string(scope)
		if name == "" {
			name = "default"
		}
		t.Run(name, func(t *testing.T) {
			got, err := packScope(t, dir, scope, ModeCanonical, FormatYAML)
			if err != nil {
				t.Fatal(err)
			}
			if packedOwner(t, got, "teamA") != "team-a" || packedOwner(t, got, "teamB") != "team-b" {
				t.Fatalf("%s scope leaked anchors:\n%s", name, got)
			}
		})
	}
}

func TestPack_Anchors_DocumentHintNamesNearestSibling(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"teamA/svc.yml":   "svc:\n  <<: *defaults\n  name: a1\n",
		"teamB/@defs.yml": "defaults: &defaults\n  owner: team-b\n",
	})
	_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	want := `unknown anchor "defaults" in teamA/svc.yml:2:7: it is defined in teamA/@defs.yml; use --anchors folder or --anchors global`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("document hint = %v, want %s", err, want)
	}
	if strings.Contains(err.Error(), "teamB/@defs.yml") {
		t.Fatalf("document hint named the sibling definition: %v", err)
	}
}

func TestPack_Anchors_FolderAmbiguous(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@a.yml":  "defaults: &defaults\n  owner: a\n",
		"teamA/@b.yml":  "defaults: &defaults\n  owner: b\n",
		"teamA/svc.yml": "svc: *defaults\n",
	})
	_, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err == nil {
		t.Fatal("two definitions in one folder should be ambiguous")
	}
	want := `anchor "defaults" used at teamA/svc.yml:1:6 is ambiguous: defined at teamA/@a.yml:1:11 and teamA/@b.yml:1:11; rename one or define it closer to where it is used`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func TestPack_Anchors_FileScopeDocumentAmbiguous(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m.yml": "a: &x 1\n---\nb: &x 2\n---\nc: *x\n",
	})
	_, err := packScope(t, dir, AnchorsFile, ModeCanonical, FormatYAML)
	if err == nil {
		t.Fatal("two definitions in other documents of one file should be ambiguous")
	}
	want := `anchor "x" used at m.yml:5:4 is ambiguous:`
	if !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "m.yml:1:4") || !strings.Contains(err.Error(), "m.yml:3:4") {
		t.Fatalf("error = %v", err)
	}
}

func TestPack_Anchors_GlobalUnrelatedFoldersAmbiguous(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@a.yml": "defaults: &defaults\n  owner: a\n",
		"teamB/@b.yml": "defaults: &defaults\n  owner: b\n",
		"root.yml":     "use: *defaults\n",
	})
	_, err := packScope(t, dir, AnchorsGlobal, ModeCanonical, FormatYAML)
	if err == nil {
		t.Fatal("a root alias should not pick one of two unrelated definitions")
	}
	want := `anchor "defaults" used at root.yml:1:6 is ambiguous: defined at teamA/@a.yml:1:11 and teamB/@b.yml:1:11; rename one or define it closer to where it is used`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %s", err, want)
	}

	_, err = packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "defaults"`) || !strings.Contains(err.Error(), "use --anchors global") {
		t.Fatalf("folder scope error = %v", err)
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
	if packedOwner(t, got, "teamA") != "team-a" {
		t.Fatalf("nearest folder anchor lost:\n%s", got)
	}
	if packedOwner(t, got, "teamB") != "root" {
		t.Fatalf("root anchor not visible:\n%s", got)
	}
}

func TestPack_Anchors_NearestParentFolders(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@root.yml":        "defaults: &defaults\n  owner: root\n",
		"team/@mid.yml":    "defaults: &defaults\n  owner: mid\n",
		"team/svc/use.yml": "use: *defaults\n",
	})
	for _, scope := range []AnchorScope{AnchorsFolder, AnchorsGlobal} {
		got, err := packScope(t, dir, scope, ModeCanonical, FormatYAML)
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
			t.Fatal(err)
		}
		use := doc["team"].(map[string]any)["svc"].(map[string]any)["use"].(map[string]any)["use"].(map[string]any)
		if use["owner"] != "mid" {
			t.Fatalf("%s nearest parent lost:\n%s", scope, got)
		}
	}
}

func TestPack_Anchors_FolderRegularFileIsShared(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"svc.yml":  "svc: *defaults\n",
	})
	got, err := packScope(t, dir, AnchorsFolder, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "owner: team-a") {
		t.Fatalf("regular file anchor was not shared in folder mode:\n%s", got)
	}
}

func TestPack_Anchors_MultiDocument(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"f.yml": "a: &x 1\n---\nb: *x\n",
	})
	_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	want := `unknown anchor "x" in f.yml:3:4: it is defined in an earlier document of the same file (f.yml:1:4); use --anchors file`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("document scope error = %v, want %s", err, want)
	}
	for _, scope := range []AnchorScope{AnchorsFile, AnchorsFolder, AnchorsGlobal} {
		got, err := packScope(t, dir, scope, ModeCanonical, FormatYAML)
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		if !strings.Contains(got, "a: 1") || !strings.Contains(got, "b: 1") {
			t.Fatalf("%s multi-document pack:\n%s", scope, got)
		}
	}
}

func TestPack_Anchors_LocalReuseEveryScope(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"a/svc.yml": "defaults: &defaults\n  owner: a\nuse: *defaults\n",
		"b/svc.yml": "defaults: &defaults\n  owner: b\nuse: *defaults\n",
		"c/svc.yml": "defaults: &defaults\n  owner: c\nuse: *defaults\n",
	})
	for _, scope := range []AnchorScope{AnchorsDocument, AnchorsFile, AnchorsFolder, AnchorsGlobal} {
		got, err := packScope(t, dir, scope, ModeCanonical, FormatYAML)
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		if !strings.Contains(got, "owner: a") || !strings.Contains(got, "owner: b") || !strings.Contains(got, "owner: c") {
			t.Fatalf("%s local reuse:\n%s", scope, got)
		}
		preserved, err := packScope(t, dir, scope, ModePreserve, FormatYAML)
		if err != nil {
			t.Fatalf("%s preserve: %v", scope, err)
		}
		if !strings.Contains(preserved, "&defaults") || !strings.Contains(preserved, "*defaults") {
			t.Fatalf("%s preserve dropped local anchors:\n%s", scope, preserved)
		}
	}
}

func TestPack_Anchors_V1TreePacksIdenticallyUnderDefault(t *testing.T) {
	// A tree that packs in v1 without shared anchors uses only local aliases.
	// The new default is global, and local aliases still resolve in their own
	// document even when many files reuse &defaults.
	dir := createTestDir(t, map[string]string{
		"a/svc.yml": "defaults: &defaults\n  timeout: 1\napp:\n  <<: *defaults\n  name: a\n",
		"b/svc.yml": "defaults: &defaults\n  timeout: 2\napp:\n  <<: *defaults\n  name: b\n",
		"plain.yml": "name: plain\n",
	})
	v1, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModeCanonical, Format: FormatYAML})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != v1 {
		t.Fatalf("default pack differs from document scope\n--- default ---\n%s--- document ---\n%s", got, v1)
	}
}

func TestPack_Anchors_Issue209(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		".x.yml": "name: Lint\n",
		"a.yml":  "lint: &lint !include .x.yml\nuse: *lint\n",
		"b.yml":  "steps:\n  - *lint\n",
	})
	// The new default is global, so the repro packs with no anchors option.
	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		got, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: mode, Format: FormatYAML})
		if err != nil {
			t.Fatalf("default %s: %v", mode, err)
		}
		if !strings.Contains(string(got), "name: Lint") {
			t.Fatalf("default %s output:\n%s", mode, got)
		}
	}

	_, err := packScope(t, dir, AnchorsDocument, ModeCanonical, FormatYAML)
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "lint" in b.yml:2:5: it is defined in a.yml; use --anchors folder or --anchors global`) {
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
		t.Fatalf("folder include anchor:\n%s", got)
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
	_, err := Pack(context.Background(), PackOptions{Dir: dir, Anchors: "nope"})
	if err == nil {
		t.Fatal("expected invalid anchors")
	}
	if !errors.Is(err, ErrInvalidAnchors) {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), `"nope"`) {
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
