package pack

import (
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/filetree"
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
		t.Fatalf("nested folder did not see parent anchor: %#v", got)
	}
	if getNestedMap(t, getNestedMap(t, getNestedMap(t, got, "teamB"), "svc"), "svc")["owner"] != "root" {
		t.Fatalf("root anchor not visible: %#v", got)
	}
}

func TestFolderScope_SameFolderAmbiguous(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@a.yml":  "defaults: &defaults\n  owner: a\n",
		"teamA/@b.yml":  "defaults: &defaults\n  owner: b\n",
		"teamA/svc.yml": "svc: *defaults\n",
	}, nil)
	_, err := packMap(t, dir, folderOpts(dir))
	assertErrorContains(t, err, `anchor "defaults" used at teamA/svc.yml:1:6 is ambiguous`)
	assertErrorContains(t, err, "teamA/@a.yml:1:11")
	assertErrorContains(t, err, "teamA/@b.yml:1:11")
}

func TestFolderScope_RegularFileIsShared(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "defaults: &defaults\n  owner: a\n",
		"svc.yml":  "svc: *defaults\n",
	}, nil)
	log := &warnLog{}
	opts := folderOpts(dir)
	opts.Logger = log
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)
	if getNestedMap(t, got, "svc")["owner"] != "a" {
		t.Fatalf("regular file anchor was not shared: %#v", got)
	}
	for _, msg := range log.msgs {
		if strings.Contains(msg, "Failed to collect anchors") {
			t.Fatalf("folder scope warned about valid YAML: %v", log.msgs)
		}
	}
}

func TestFolderScope_EarlierDocumentAndHiddenSibling(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"svc.yml": "a: &x 1\n---\nb: *x\n",
	}, nil)
	got, err := packMap(t, dir, folderOpts(dir))
	assertNoError(t, err)
	if got["b"] != 1 {
		t.Fatalf("folder scope should share documents of one file: %#v", got)
	}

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
	opts := &Options{TagOrigins: filetree.NewTagOrigins()}
	opts.TagOrigins.Files[n] = "@defs.yml"
	if got := PackedAnchorLoc(n, opts); got != "@defs.yml:2:3" {
		t.Fatalf("loc with origin = %q", got)
	}
}

func TestAnchorRegistry_Resolve(t *testing.T) {
	reg := &AnchorRegistry{scope: anchorsFolder, defs: []anchorDef{
		{name: "d", file: "defs.yml", dir: ".", line: 1, col: 1, node: scalarNode("plain")},
		{name: "d", file: "@root.yml", dir: ".", line: 1, col: 1, node: scalarNode("root")},
		{name: "d", file: "teamA/@defs.yml", dir: "teamA", line: 1, col: 1, node: scalarNode("a")},
	}}
	got, ok, err := reg.resolve("d", "teamA/svc.yml", 0)
	if err != nil || !ok || got.file != "teamA/@defs.yml" {
		t.Fatalf("nearest lookup = %+v, %v, %v", got, ok, err)
	}
	_, _, err = reg.resolve("d", "other/svc.yml", 0)
	if err == nil || !strings.Contains(err.Error(), "is ambiguous") {
		t.Fatalf("root folder has two definitions: %v", err)
	}
	if _, ok, err := reg.resolve("missing", "teamA/svc.yml", 0); ok || err != nil {
		t.Fatal("missing name should not resolve")
	}
	if _, ok, err := (*AnchorRegistry)(nil).resolve("d", "a.yml", 0); ok || err != nil {
		t.Fatal("nil registry should not resolve")
	}
	if !onAncestorChain("teamA/sub", "teamA") || !onAncestorChain("teamA", ".") || onAncestorChain("teamA", "teamA/sub") {
		t.Fatal("ancestor chain")
	}
	if anchorDir("svc.yml") != "." {
		t.Fatal("root file dir")
	}
	if joinAnchorLocs(nil) != "" || joinAnchorLocs([]anchorDef{{file: "a.yml", line: 1, col: 1}}) != "a.yml:1:1" {
		t.Fatal("join locations")
	}
	three := joinAnchorLocs([]anchorDef{
		{file: "a.yml", line: 1, col: 1},
		{file: "b.yml", line: 1, col: 1},
		{file: "c.yml", line: 1, col: 1},
	})
	if three != "a.yml:1:1, b.yml:1:1, and c.yml:1:1" {
		t.Fatalf("three locations = %q", three)
	}
}

func TestFyamlAnchors_FileScopeSharesDocuments(t *testing.T) {
	node := scalarNode("one")
	reg := &AnchorRegistry{scope: anchorsFile, defs: []anchorDef{
		{name: "d", file: "svc.yml", doc: 0, node: node},
	}}
	p := newFyamlAnchors(reg, anchorsFile)
	ctx := p.contextFor("svc.yml")
	if err := ctx.BeginDocument(); err != nil {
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
		t.Fatalf("file scope should share another document: %v %v %v", got, found, err)
	}

	var nilPlugin *fyamlAnchors
	nilCtx := &fyamlAnchorCtx{p: nilPlugin}
	if err := nilCtx.unresolvedAnchor("d"); err != nil {
		t.Fatalf("nil plugin unresolved = %v", err)
	}
	opts := &Options{Anchors: anchorsFolder}
	if AnchorPluginForFile(opts, nil) == nil {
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
	reg := &AnchorRegistry{}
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
	var h *AnchorHintPolicy
	if got := h.suggestion("d", "svc.yml"); got != "use --anchors global" {
		t.Fatalf("nil hint suggestion = %q", got)
	}
}

func TestFormatAmbiguousAnchor(t *testing.T) {
	msg, ok := formatAmbiguousAnchor(`anchor "defaults" is ambiguous: defined at a.yml:1:1 and b.yml:1:1; rename one or define it closer to where it is used`, "svc.yml", 2, 7)
	if !ok || msg != `anchor "defaults" used at svc.yml:2:7 is ambiguous: defined at a.yml:1:1 and b.yml:1:1; rename one or define it closer to where it is used` {
		t.Fatalf("formatted = %q, %v", msg, ok)
	}
	if _, ok := formatAmbiguousAnchor("anchor nope", "svc.yml", 1, 1); ok {
		t.Fatal("plain message treated as ambiguous")
	}
	if !isAnchorLookupError(fmt.Errorf(`anchor "d" is ambiguous: x`)) || isAnchorLookupError(nil) {
		t.Fatal("lookup error detection")
	}
}
