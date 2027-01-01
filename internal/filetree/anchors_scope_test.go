package filetree

import (
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

type warnLog struct{ msgs []string }

func (w *warnLog) Debugf(string, ...interface{}) {}
func (w *warnLog) Warnf(format string, args ...interface{}) {
	w.msgs = append(w.msgs, fmt.Sprintf(format, args...))
}

func folderOpts(dir string) *Options {
	return &Options{Anchors: anchorsFolder, PackDir: dir, Chroot: dir, Mode: ModeCanonical, EnableIncludes: true}
}

func TestFolderScope_NearestAndRoot(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":    "defaults: &defaults\n  owner: root\n",
		"teamA/@defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"teamA/svc.yml":   "svc: *defaults\n",
		"teamB/svc.yml":   "svc: *defaults\n",
		"teamA/sub/x.yml": "svc: *defaults\n",
	}, nil)
	got, err := packMap(t, dir, folderOpts(dir))
	assertNoError(t, err)
	teamA := getNestedMap(t, got, "teamA")
	if getNestedMap(t, getNestedMap(t, teamA, "svc"), "svc")["owner"] != "team-a" {
		t.Fatalf("nearest folder anchor lost: %#v", got)
	}
	if getNestedMap(t, getNestedMap(t, getNestedMap(t, teamA, "sub"), "x"), "svc")["owner"] != "team-a" {
		t.Fatalf("nested folder did not see parent @ anchor: %#v", got)
	}
	if getNestedMap(t, getNestedMap(t, getNestedMap(t, got, "teamB"), "svc"), "svc")["owner"] != "root" {
		t.Fatalf("root @ anchor not visible: %#v", got)
	}
}

func TestFolderScope_SameFolderDuplicate(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@a.yml":  "defaults: &defaults\n  owner: a\n",
		"teamA/@b.yml":  "defaults: &defaults\n  owner: b\n",
		"teamA/svc.yml": "svc: *defaults\n",
	}, nil)
	_, err := packMap(t, dir, folderOpts(dir))
	assertErrorContains(t, err, `anchor "defaults" is defined more than once`)
	assertErrorContains(t, err, "teamA/@a.yml:")
	assertErrorContains(t, err, "teamA/@b.yml:")
}

func TestFolderScope_RegularFileStaysDocumentLocal(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "defaults: &defaults\n  owner: a\n",
		"svc.yml":  "svc: *defaults\n",
	}, nil)
	log := &warnLog{}
	opts := folderOpts(dir)
	opts.Logger = log
	_, err := packMap(t, dir, opts)
	assertErrorContains(t, err, `unknown anchor "defaults" in svc.yml:1:6: it is defined in defs.yml, which is not an @ file, so it is not shared in folder mode; move it to an @ file or use --anchors global`)
	if strings.Contains(err.Error(), "YAML/JSON syntax error") {
		t.Fatalf("folder scope kept the syntax prefix: %v", err)
	}
	for _, msg := range log.msgs {
		if strings.Contains(msg, "Failed to collect anchors") {
			t.Fatalf("folder scope warned about valid YAML: %v", log.msgs)
		}
	}
}

func TestFolderScope_EarlierDocumentAndHiddenAtFile(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"svc.yml": "a: &x 1\n---\nb: *x\n",
	}, nil)
	_, err := packMap(t, dir, folderOpts(dir))
	assertErrorContains(t, err, `unknown anchor "x" in svc.yml:3:4: it is defined in an earlier document of the same file (svc.yml:1:4); use --anchors global`)

	hidden := createTestDir(t, map[string]string{
		"teamA/@defs.yml": "defaults: &defaults\n  owner: a\n",
		"teamB/svc.yml":   "svc: *defaults\n",
	}, nil)
	_, err = packMap(t, hidden, folderOpts(hidden))
	assertErrorContains(t, err, `unknown anchor "defaults" in teamB/svc.yml:1:6: it is defined in teamA/@defs.yml; use --anchors global`)
}

func TestFolderScope_IncludeSiteAnchor(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		".x.yml":    "name: Lint\n",
		"@defs.yml": "lint: &lint !include .x.yml\n",
		"b.yml":     "steps:\n  - *lint\n",
	}, nil)
	got, err := packMap(t, dir, folderOpts(dir))
	assertNoError(t, err)
	steps, ok := got["steps"].([]interface{})
	if !ok || len(steps) != 1 {
		t.Fatalf("include-site anchor not collected: %#v", got)
	}
	if asMapShared(t, steps[0])["name"] != "Lint" {
		t.Fatalf("include-site anchor not collected: %#v", got)
	}
}

func TestPackedAnchorLoc(t *testing.T) {
	if PackedAnchorLoc(nil, nil) != "" {
		t.Fatal("nil node should have empty location")
	}
	n := &yaml.Node{Line: 2, Column: 3}
	if got := PackedAnchorLoc(n, nil); got != "2:3" {
		t.Fatalf("loc without origin = %q", got)
	}
	opts := &Options{tagOrigins: newTagOrigins()}
	opts.tagOrigins.files[n] = "@defs.yml"
	if got := PackedAnchorLoc(n, opts); got != "@defs.yml:2:3" {
		t.Fatalf("loc with origin = %q", got)
	}
}

func TestAnchorRegistry_LookupAndDuplicates(t *testing.T) {
	if err := (*anchorRegistry)(nil).checkDuplicates(); err != nil {
		t.Fatal(err)
	}
	reg := &anchorRegistry{scope: anchorsFolder, defs: []anchorDef{
		{name: "d", file: "defs.yml", dir: ".", atFile: false, line: 1, col: 1},
		{name: "d", file: "@root.yml", dir: ".", atFile: true, line: 1, col: 1, node: scalarNode("root")},
		{name: "d", file: "teamA/@defs.yml", dir: "teamA", atFile: true, line: 1, col: 1, node: scalarNode("a")},
	}}
	if err := reg.checkDuplicates(); err != nil {
		t.Fatal(err)
	}
	got, ok := reg.lookup("d", "teamA/svc.yml")
	if !ok || got.file != "teamA/@defs.yml" {
		t.Fatalf("nearest lookup = %+v, %v", got, ok)
	}
	got, ok = reg.lookup("d", "teamB/svc.yml")
	if !ok || got.file != "@root.yml" {
		t.Fatalf("root lookup = %+v, %v", got, ok)
	}
	if _, ok := reg.lookup("missing", "teamA/svc.yml"); ok {
		t.Fatal("missing name should not resolve")
	}
	if _, ok := (*anchorRegistry)(nil).lookup("d", "a.yml"); ok {
		t.Fatal("nil registry should not resolve")
	}
	if !folderVisible(".", "teamA") || !folderVisible("teamA", "teamA") || !folderVisible("teamA", "teamA/sub") {
		t.Fatal("folder visibility")
	}
	if folderDepth(".") != 0 || folderDepth("teamA/sub") != 2 {
		t.Fatal("folder depth")
	}
	if anchorDir("svc.yml") != "." {
		t.Fatal("root file dir")
	}
}

func TestFyamlAnchors_FolderSharePrior(t *testing.T) {
	p := newFyamlAnchors(&anchorRegistry{scope: anchorsFolder}, anchorsFolder)
	ctx := p.contextFor("@defs.yml", true)
	if err := ctx.BeginDocument(); err != nil {
		t.Fatal(err)
	}
	node := scalarNode("one")
	if err := ctx.DefineAnchor("d", node); err != nil {
		t.Fatal(err)
	}
	if err := ctx.EndDocument(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatal(err)
	}
	got, found, err := ctx.ResolveAlias("d")
	if err != nil || !found || got != node {
		t.Fatalf("folder @ file should share prior documents: %v %v %v", got, found, err)
	}

	plain := p.contextFor("svc.yml", false)
	if err := plain.BeginDocument(); err != nil {
		t.Fatal(err)
	}
	if err := plain.DefineAnchor("d", node); err != nil {
		t.Fatal(err)
	}
	if err := plain.EndDocument(); err != nil {
		t.Fatal(err)
	}
	if err := plain.BeginDocument(); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := plain.ResolveAlias("d"); found {
		t.Fatal("regular file should not share prior documents in folder mode")
	}

	var nilPlugin *fyamlAnchors
	nilCtx := &fyamlAnchorCtx{p: nilPlugin}
	if nilCtx.sharePrior() {
		t.Fatal("nil plugin should not share prior documents")
	}
	if err := nilCtx.unresolvedAnchor("d"); err != nil {
		t.Fatalf("nil plugin unresolved = %v", err)
	}
	same := &fyamlAnchorCtx{
		p:    newFyamlAnchors(&anchorRegistry{scope: anchorsFolder, defs: []anchorDef{{name: "d", file: "svc.yml"}}}, anchorsFolder),
		file: "svc.yml",
	}
	if err := same.unresolvedAnchor("d"); err != nil {
		t.Fatalf("same-file definition should stay unresolved: %v", err)
	}
	opts := &Options{Anchors: anchorsFolder}
	if anchorPluginForFile(opts, nil) == nil {
		t.Fatal("nil file should still return the plugin")
	}
}

func TestFolderScope_IncludeReservedTag(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"piece.yml": "name: !hide secret\n",
		"@defs.yml": "lint: &lint !include piece.yml\n",
		"b.yml":     "steps:\n  - *lint\n",
	}, nil)
	_, err := packMap(t, dir, folderOpts(dir))
	if err == nil || !strings.Contains(err.Error(), "!hide") {
		t.Fatalf("reserved include tag error = %v", err)
	}
}

func TestCollectAnchors_RelPathFallback(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("a: &x 1\n"), &node); err != nil {
		t.Fatal(err)
	}
	reg := &anchorRegistry{}
	collectAnchorsFromNode(&node, &collectContext{registry: reg, filePath: "only.yml", opts: &Options{}})
	if len(reg.defs) != 1 || reg.defs[0].file != "only.yml" {
		t.Fatalf("defs = %+v", reg.defs)
	}
	collectAnchorsFromNode(nil, &collectContext{registry: reg, opts: &Options{}})
	collectAnchorsFromNode(&node, &collectContext{registry: reg, filePath: "only.yml", opts: &Options{}})
	if len(reg.defs) != 1 {
		t.Fatalf("same place should count once: %+v", reg.defs)
	}
}

func TestAnchorHint_NilSuggestion(t *testing.T) {
	var h *anchorHintPolicy
	if got := h.suggestion("d", "svc.yml"); got != "use --anchors global" {
		t.Fatalf("nil hint suggestion = %q", got)
	}
}
