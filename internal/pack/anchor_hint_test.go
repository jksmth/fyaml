package pack

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestAnchorHint_Issue129(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":       "defaults: &d\n  timeout: 30\n  retries: 3\n",
		"entities/item1.yml": "item:\n  cfg: *d\n",
	}, nil)

	for _, mode := range []Mode{ModePreserve, ModeCanonical} {
		t.Run(string(mode), func(t *testing.T) {
			opts := &Options{PackDir: dir, Anchors: anchorsDocument, Mode: mode}
			_, err := packMap(t, dir, opts)
			const want = `unknown anchor "d" in entities/item1.yml:2:8: it is defined in @anchors.yml; use --anchors folder or --anchors global`
			assertErrorContains(t, err, want)
			if strings.Contains(err.Error(), "YAML/JSON syntax error") {
				t.Fatalf("unknown anchor kept the syntax prefix: %v", err)
			}
			if opts.AnchorHint == nil || !anchorHintOf(opts).built {
				t.Fatal("anchor name index was not built after an unknown alias")
			}
		})
	}
}

func TestAnchorHint_UnknownAnchorUnchanged(t *testing.T) {
	// No file defines the name, so the host's ordinary message stays.
	dir := createTestDir(t, map[string]string{
		"entities/item1.yml": "item:\n  cfg: *missing\n",
		"other.yml":          "name: svc\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument, Mode: ModePreserve}
	_, err := packMap(t, dir, opts)
	assertErrorContains(t, err, `unknown anchor "missing" in entities/item1.yml:2:8: referenced`)
	if strings.Contains(err.Error(), "YAML/JSON syntax error") || strings.Contains(err.Error(), "'missing'") {
		t.Fatalf("missing anchor error = %v", err)
	}
	if strings.Contains(err.Error(), "--anchors global") {
		t.Fatalf("error names the flag for an anchor defined nowhere: %v", err)
	}
	if opts.AnchorHint == nil || !anchorHintOf(opts).built {
		t.Fatal("looking up a missing name should still build the index")
	}
}

func TestAnchorHint_SameFileKeepsOrdinaryError(t *testing.T) {
	// Defined later in this document: YAML's own rule, located with double quotes.
	dir := createTestDir(t, map[string]string{
		"item.yml": "item:\n  cfg: *d\ndefaults: &d\n  timeout: 30\n",
	}, nil)
	_, err := packMap(t, dir, &Options{PackDir: dir, Anchors: anchorsDocument})
	assertErrorContains(t, err, `unknown anchor "d" in item.yml:2:8: referenced`)
	if strings.Contains(err.Error(), "--anchors global") {
		t.Fatalf("error names the flag for a later same-document anchor: %v", err)
	}
}

func TestAnchorHint_EarlierDocument(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m.yml": "a: &x 1\n---\nb: *x\n",
	}, nil)
	_, err := packMap(t, dir, &Options{PackDir: dir, Anchors: anchorsDocument})
	assertErrorContains(t, err, `unknown anchor "x" in m.yml:3:4: it is defined in an earlier document of the same file (m.yml:1:4); use --anchors file`)

	atDir := createTestDir(t, map[string]string{
		"@m.yml": "a: &x 1\n---\nb: *x\n",
	}, nil)
	_, err = packMap(t, atDir, &Options{PackDir: atDir, Anchors: anchorsDocument})
	assertErrorContains(t, err, `unknown anchor "x" in @m.yml:3:4: it is defined in an earlier document of the same file (@m.yml:1:4); use --anchors file`)
}

func TestAnchorHint_NotBuiltOnSuccess(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"plain.yml": "name: svc\ncount: 1\n",
		"local.yml": "defaults: &d\n  timeout: 30\nitem:\n  cfg: *d\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument, Mode: ModeCanonical}
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)
	// Root files merge into the pack root, so the local alias is a top-level key.
	if asMapShared(t, getNestedMap(t, got, "item")["cfg"])["timeout"] != 30 {
		t.Fatalf("local alias did not resolve: %#v", got)
	}
	if opts.AnchorHint == nil {
		t.Fatal("hint policy was not installed")
	}
	if anchorHintOf(opts).built {
		t.Fatal("anchor name index was built for a pack that succeeded")
	}

	// Preserve mode keeps the alias text and still does not index.
	pres := &Options{PackDir: dir, Anchors: anchorsDocument, Mode: ModePreserve}
	tree, err := NewTree(dir)
	assertNoError(t, err)
	result, err := tree.Marshal(pres)
	assertNoError(t, err)
	out := dumpNode(t, result)
	if !strings.Contains(out, "&d") || !strings.Contains(out, "*d") {
		t.Fatalf("preserve output changed:\n%s", out)
	}
	if pres.AnchorHint == nil || anchorHintOf(pres).built {
		t.Fatal("preserve pack built the anchor name index")
	}
}

func TestAnchorHint_AnchorsOnUnchanged(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":       "defaults: &d\n  timeout: 30\n  retries: 3\n",
		"entities/item1.yml": "item:\n  cfg: *d\n",
	}, nil)

	canon := &Options{PackDir: dir, Anchors: "global", Mode: ModeCanonical}
	got, err := packMap(t, dir, canon)
	assertNoError(t, err)
	assertTimeout(t, got, "defaults")
	item := getNestedMap(t, getNestedMap(t, got, "entities"), "item1")
	assertTimeout(t, getNestedMap(t, item, "item"), "cfg")
	if canon.AnchorHint != nil {
		t.Fatal("anchors-on pack installed the hint policy")
	}

	pres := &Options{PackDir: dir, Anchors: "global", Mode: ModePreserve}
	tree, err := NewTree(dir)
	assertNoError(t, err)
	result, err := tree.Marshal(pres)
	assertNoError(t, err)
	out := dumpNode(t, result)
	if !strings.Contains(out, "&d") || !strings.Contains(out, "*d") || !strings.Contains(out, "timeout: 30") {
		t.Fatalf("anchors-on preserve output:\n%s", out)
	}
	if pres.AnchorHint != nil {
		t.Fatal("anchors-on preserve pack installed the hint policy")
	}
}

func TestAnchorHint_SiblingFoldersNameNearest(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"teamA/@defs.yml": "defaults: &defaults\n  owner: team-a\n",
		"teamA/svc.yml":   "svc:\n  <<: *defaults\n  name: a1\n",
		"teamB/@defs.yml": "defaults: &defaults\n  owner: team-b\n",
	}, nil)
	_, err := packMap(t, dir, &Options{PackDir: dir, Anchors: anchorsDocument})
	assertErrorContains(t, err, `unknown anchor "defaults" in teamA/svc.yml:2:7: it is defined in teamA/@defs.yml; use --anchors folder or --anchors global`)
	if strings.Contains(err.Error(), "teamB/@defs.yml") {
		t.Fatalf("document hint named the sibling definition: %v", err)
	}

	_, err = packMap(t, dir, &Options{PackDir: dir, Anchors: anchorsFile})
	assertErrorContains(t, err, `unknown anchor "defaults" in teamA/svc.yml:2:7: it is defined in teamA/@defs.yml; use --anchors folder or --anchors global`)
	if strings.Contains(err.Error(), "teamB/@defs.yml") {
		t.Fatalf("file hint named the sibling definition: %v", err)
	}
}

func TestAnchorHint_LastOtherFile(t *testing.T) {
	// z.yml sorts last among the files that define d, and that is the one named.
	dir := createTestDir(t, map[string]string{
		"@a.yml":  "defaults: &d\n  timeout: 1\n",
		"use.yml": "item:\n  cfg: *d\n",
		"z.yml":   "defaults: &d\n  timeout: 30\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument}
	_, err := packMap(t, dir, opts)
	assertErrorContains(t, err, `unknown anchor "d" in use.yml:2:8: it is defined in z.yml; use --anchors folder or --anchors global`)
	if strings.Contains(err.Error(), "@a.yml") {
		t.Fatalf("error names an earlier definition: %v", err)
	}
}

func TestAnchorHint_AnchorAfterUnknownAlias(t *testing.T) {
	// a-use.yml sorts first, so the hint is raised before z-late.yml is packed.
	// &d sits after an alias the default parser would reject; the index still
	// has to see it.
	dir := createTestDir(t, map[string]string{
		"a-use.yml":  "item:\n  cfg: *d\n",
		"z-late.yml": "use: *nope\ndefaults: &d\n  timeout: 9\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument}
	_, err := packMap(t, dir, opts)
	assertErrorContains(t, err, `unknown anchor "d" in a-use.yml:2:8: it is defined in z-late.yml; use --anchors folder or --anchors global`)
}

func TestAnchorHint_MergeKey(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":       "defaults: &d\n  timeout: 30\n",
		"entities/item1.yml": "item:\n  cfg:\n    <<: *d\n    name: x\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument}
	_, err := packMap(t, dir, opts)
	assertErrorContains(t, err, `unknown anchor "d" in entities/item1.yml:3:9: it is defined in @anchors.yml; use --anchors folder or --anchors global`)
}

func TestAnchorHint_Context(t *testing.T) {
	local := scalarNode("local")
	var calls int
	h := &AnchorHintPolicy{build: func() map[string][]string {
		calls++
		return map[string][]string{"d": {"@a.yml", "use.yml", "z.yml"}}
	}}

	ctx, err := h.forFile("use.yml").NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	if err := ctx.DefineAnchor("d", local); err != nil {
		t.Fatalf("DefineAnchor: %v", err)
	}
	got, found, err := ctx.ResolveAlias("d")
	if err != nil || !found || got != local {
		t.Fatalf("same-document alias: got (%v, %v, %v)", got, found, err)
	}
	if calls != 0 || h.built {
		t.Fatal("a resolved alias built the index")
	}
	if err := ctx.EndDocument(); err != nil {
		t.Fatalf("EndDocument: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	// The next document does not see the previous one.
	_, found, err = ctx.ResolveAlias("d")
	if found || err == nil || !strings.Contains(err.Error(), "earlier document of the same file") || !strings.Contains(err.Error(), "in use.yml") {
		t.Fatalf("cross-document alias: found=%v err=%v", found, err)
	}
	if calls != 0 {
		t.Fatalf("same-file earlier document built the index: calls=%d", calls)
	}

	other, err := h.forFile("z.yml").NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}
	if err := other.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	_, _, err = other.ResolveAlias("d")
	if err == nil || !strings.Contains(err.Error(), "defined in use.yml") || !strings.Contains(err.Error(), "in z.yml") {
		t.Fatalf("current file should be skipped: %v", err)
	}
	if calls != 1 {
		t.Fatalf("index rebuilt: calls=%d", calls)
	}

	fresh := &AnchorHintPolicy{build: func() map[string][]string {
		return map[string][]string{"d": {"a.yml", "a.yml"}}
	}}
	same, err := fresh.forFile("a.yml").NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}
	if err := same.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	got, found, err = same.ResolveAlias("d")
	if err != nil || found || got != nil {
		t.Fatalf("same-file only: got (%v, %v, %v), want not found", got, found, err)
	}

	bare := &AnchorHintCtx{}
	if err := bare.EndDocument(); err != nil {
		t.Fatalf("EndDocument: %v", err)
	}
	got, found, err = bare.ResolveAlias("d")
	if err != nil || found || got != nil {
		t.Fatalf("nil policy: got (%v, %v, %v)", got, found, err)
	}
	if AnchorHintPlugin(nil, nil) != nil || AnchorHintPlugin(&Options{}, &Node{}) != nil {
		t.Fatal("AnchorHintPlugin returned a plugin without a hint")
	}
}

func TestAnchorHint_IndexOnceConcurrent(t *testing.T) {
	var calls int
	var mu sync.Mutex
	h := &AnchorHintPolicy{build: func() map[string][]string {
		mu.Lock()
		calls++
		mu.Unlock()
		return map[string][]string{"d": {"other.yml"}}
	}}
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, err := h.forFile("a.yml").NewAliasDataContext(yaml.AliasDataServices{})
			if err != nil {
				errCh <- err
				return
			}
			if err := ctx.BeginDocument(); err != nil {
				errCh <- err
				return
			}
			_, _, err = ctx.ResolveAlias("d")
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err == nil || !strings.Contains(err.Error(), "defined in other.yml") {
			t.Fatalf("concurrent resolve: %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("index builds = %d, want 1", calls)
	}
}

func TestPermissiveAnchors(t *testing.T) {
	p := permissiveAnchors{}
	ctx, err := p.NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	local := scalarNode("local")
	if err := ctx.DefineAnchor("d", local); err != nil {
		t.Fatalf("DefineAnchor: %v", err)
	}
	got, found, err := ctx.ResolveAlias("d")
	if err != nil || !found || got != local {
		t.Fatalf("known alias: got (%v, %v, %v)", got, found, err)
	}
	if err := ctx.EndDocument(); err != nil {
		t.Fatalf("EndDocument: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	got, found, err = ctx.ResolveAlias("d")
	if err != nil || !found || got == nil || got.Tag != "!!null" {
		t.Fatalf("unknown alias: got (%v, %v, %v), want null", got, found, err)
	}
}

func TestIndexAnchorNames(t *testing.T) {
	if indexAnchorNames(nil, nil) == nil {
		t.Fatal("nil root should return an empty index")
	}
	walkAnchors(nil, func(string) {})
	walkAnchors(&yaml.Node{Anchor: "skip"}, nil)

	dir := createTestDir(t, map[string]string{
		"ok.yml":     "good: &kept\n  a: 1\n---\nbad: [\n",
		"empty.yml":  "",
		"nested.yml": "wrap:\n  inner: &inner\n    n: 1\n",
	}, nil)
	abs, err := filepath.Abs(dir)
	assertNoError(t, err)

	gonePath := filepath.Join(abs, "gone.yml")
	if err := os.WriteFile(gonePath, []byte("a: &gone 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	goneInfo, err := os.Stat(gonePath)
	assertNoError(t, err)
	if err := os.Remove(gonePath); err != nil {
		t.Fatal(err)
	}

	skipSymlinks(t)
	linkPath := filepath.Join(abs, "link.yml")
	mustSymlink(t, abs, linkPath)
	linkInfo, err := os.Lstat(linkPath)
	assertNoError(t, err)

	tree, err := NewTree(abs)
	assertNoError(t, err)
	tree.Children = append(tree.Children,
		&Node{Info: goneInfo, FullPath: gonePath, Parent: tree},
		&Node{Info: linkInfo, FullPath: linkPath, Parent: tree},
	)

	idx := indexAnchorNames(tree, &Options{PackDir: abs})
	if got := idx["kept"]; len(got) != 1 || got[0] != "ok.yml" {
		t.Fatalf("kept = %v, want [ok.yml]", got)
	}
	if got := idx["inner"]; len(got) != 1 || got[0] != "nested.yml" {
		t.Fatalf("inner = %v, want [nested.yml]", got)
	}
	if _, ok := idx["gone"]; ok {
		t.Fatalf("missing file contributed an anchor: %v", idx["gone"])
	}

	orig := newAnchorIndexLoader
	t.Cleanup(func() { newAnchorIndexLoader = orig })
	newAnchorIndexLoader = func([]byte) (*yaml.Loader, error) {
		return nil, errors.New("loader failed")
	}
	if len(indexAnchorNames(tree, &Options{PackDir: abs})) != 0 {
		t.Fatal("loader error should skip every file")
	}
}

func TestAnchorIndex_SkipsUnsupportedYAMLVersion(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"ok.yml":  "%YAML 1.2\n---\nkept: &kept\n  n: 1\n",
		"bad.yml": "%YAML 2.0\n---\ngone: &gone\n  n: 2\n",
	}, nil)
	tree, err := NewTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	idx := indexAnchorNames(tree, &Options{PackDir: abs})
	if got := idx["kept"]; len(got) != 1 || got[0] != "ok.yml" {
		t.Fatalf("kept = %v, want [ok.yml]", got)
	}
	if _, ok := idx["gone"]; ok {
		t.Fatalf("unsupported version contributed an anchor: %v", idx["gone"])
	}
}

func TestAnchorHint_IndexNilBuild(t *testing.T) {
	empty := &AnchorHintPolicy{}
	if len(empty.index()) != 0 || !empty.built {
		t.Fatal("nil build should yield an empty index")
	}
	builtNil := &AnchorHintPolicy{build: func() map[string][]string { return nil }}
	if len(builtNil.index()) != 0 || !builtNil.built {
		t.Fatal("nil index should be replaced with an empty map")
	}
}

func TestAnchorHint_LocalMergeDoesNotIndex(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"item.yml": "defaults: &d\n  timeout: 30\nitem:\n  cfg:\n    <<: *d\n    name: x\n",
	}, nil)
	opts := &Options{PackDir: dir, Anchors: anchorsDocument, Mode: ModeCanonical}
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)
	cfg := asMapShared(t, getNestedMap(t, got, "item")["cfg"])
	if cfg["timeout"] != 30 || cfg["name"] != "x" {
		t.Fatalf("merge = %#v", cfg)
	}
	if opts.AnchorHint == nil || anchorHintOf(opts).built {
		t.Fatal("local merge built the anchor name index")
	}
}
