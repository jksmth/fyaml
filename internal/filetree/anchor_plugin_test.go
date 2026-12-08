package filetree

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func scalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func TestFyamlAnchors_ResolutionOrder(t *testing.T) {
	regNode := scalarNode("from-registry")
	other := scalarNode("from-other")
	reg := &anchorRegistry{anchors: map[string]*yaml.Node{
		"name":  regNode,
		"other": other,
	}}
	p := newFyamlAnchors(reg)
	ctx, err := p.NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}

	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	// A document that never ends must not publish its anchors.
	if err := ctx.DefineAnchor("name", scalarNode("abandoned")); err != nil {
		t.Fatalf("DefineAnchor: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	got, found, err := ctx.ResolveAlias("name")
	if err != nil || !found || got != regNode {
		t.Fatalf("before any local anchor: got (%v, %v, %v), want registry node", got, found, err)
	}
	if len(p.Used()) != 1 || p.used["name"] != 1 {
		t.Fatalf("Used after registry hit = %v counts %v", p.Used(), p.used)
	}

	priorNode := scalarNode("from-prior")
	if err := ctx.DefineAnchor("name", priorNode); err != nil {
		t.Fatalf("DefineAnchor: %v", err)
	}
	// Same-document redefinition wins over the earlier node and the registry.
	local := scalarNode("from-local")
	if err := ctx.DefineAnchor("name", local); err != nil {
		t.Fatalf("DefineAnchor: %v", err)
	}
	got, found, err = ctx.ResolveAlias("name")
	if err != nil || !found || got != local {
		t.Fatalf("current document: got (%v, %v, %v), want local node", got, found, err)
	}
	if err := ctx.EndDocument(); err != nil {
		t.Fatalf("EndDocument: %v", err)
	}

	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	got, found, err = ctx.ResolveAlias("name")
	if err != nil || !found || got != local {
		t.Fatalf("earlier document: got (%v, %v, %v), want prior node", got, found, err)
	}
	// Prior hit must not be recorded as a registry use.
	if p.used["name"] != 1 {
		t.Fatalf("registry use count = %d, want 1", p.used["name"])
	}
	got, found, err = ctx.ResolveAlias("other")
	if err != nil || !found || got != other {
		t.Fatalf("other registry anchor: got (%v, %v, %v)", got, found, err)
	}
	got, found, err = ctx.ResolveAlias("missing")
	if err != nil || found || got != nil {
		t.Fatalf("missing anchor: got (%v, %v, %v), want not found", got, found, err)
	}
	if !reflect.DeepEqual(p.Used(), []string{"name", "other"}) {
		t.Fatalf("Used = %v", p.Used())
	}
}

func TestFyamlAnchors_NilRegistry(t *testing.T) {
	p := newFyamlAnchors(nil)
	ctx, err := p.NewAliasDataContext(yaml.AliasDataServices{})
	if err != nil {
		t.Fatalf("NewAliasDataContext: %v", err)
	}
	if err := ctx.BeginDocument(); err != nil {
		t.Fatalf("BeginDocument: %v", err)
	}
	got, found, err := ctx.ResolveAlias("name")
	if err != nil || found || got != nil {
		t.Fatalf("nil registry: got (%v, %v, %v), want not found", got, found, err)
	}
	if len(p.Used()) != 0 {
		t.Fatalf("Used = %v, want empty", p.Used())
	}
}

func TestAnchorPlugin_ReusedAndTracksRegistry(t *testing.T) {
	reg1 := &anchorRegistry{anchors: map[string]*yaml.Node{}}
	opts := &Options{anchorRegistry: reg1}
	p1 := anchorPlugin(opts).(*fyamlAnchors)
	p2 := anchorPlugin(opts).(*fyamlAnchors)
	if p1 != p2 {
		t.Fatal("anchorPlugin created a second plugin for the same Options")
	}
	if p1.registry != reg1 {
		t.Fatal("plugin registry was not set")
	}

	reg2 := &anchorRegistry{anchors: map[string]*yaml.Node{"n": scalarNode("v")}}
	opts.anchorRegistry = reg2
	p3 := anchorPlugin(opts).(*fyamlAnchors)
	if p3 != p1 || p3.registry != reg2 {
		t.Fatal("anchorPlugin did not refresh the registry pointer")
	}
}

func TestEnableAnchors_DocumentPrelude(t *testing.T) {
	const defs = "defaults: &d\n  timeout: 30\n"
	tests := []struct {
		name    string
		svc     string
		wantErr string
		comment string
	}{
		{
			name:    "comment before document start",
			svc:     "# Copyright 2026 Example\n---\nname: svc\nport: 80\nconfig: *d\n",
			comment: "# Copyright 2026 Example",
		},
		{
			name: "blank line before document start",
			svc:  "\n---\nname: svc\nport: 80\nconfig: *d\n",
		},
		{
			name: "yaml directive before document start",
			svc:  "%YAML 1.1\n---\nname: svc\nport: 80\nconfig: *d\n",
		},
		{
			name:    "header comment without document start",
			svc:     "# Copyright 2026 Example\nname: svc\nport: 80\nconfig: *d\n",
			comment: "# Copyright 2026 Example",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, map[string]string{
				"@defs.yml": defs,
				"svc.yml":   tt.svc,
			}, nil)

			for _, mode := range []Mode{ModeCanonical, ModePreserve} {
				t.Run(string(mode), func(t *testing.T) {
					tree, err := NewTree(dir)
					assertNoError(t, err)
					opts := &Options{EnableAnchors: true, Mode: mode}
					result, err := tree.Marshal(opts)
					assertNoError(t, err)

					if mode == ModeCanonical {
						resultMap := asMapShared(t, result)
						if resultMap["name"] != "svc" {
							t.Errorf("name = %v", resultMap["name"])
						}
						if resultMap["port"] != 80 {
							t.Errorf("port = %v", resultMap["port"])
						}
						config := getNestedMap(t, resultMap, "config")
						if config["timeout"] != 30 {
							t.Errorf("config.timeout = %v", config["timeout"])
						}
						return
					}

					out := dumpNode(t, result.(*yaml.Node))
					if !strings.Contains(out, "name: svc") || !strings.Contains(out, "*d") {
						t.Fatalf("preserve output missing name or alias:\n%s", out)
					}
					if tt.comment != "" && !strings.Contains(out, tt.comment) {
						t.Fatalf("preserve output missing %q:\n%s", tt.comment, out)
					}
					if opts.anchorPlugin == nil || !reflect.DeepEqual(opts.anchorPlugin.Used(), []string{"d"}) {
						t.Fatalf("Used = %v", opts.anchorPlugin)
					}
				})
			}
		})
	}
}

func TestEnableAnchors_ExplicitEmptyDocumentStillRejected(t *testing.T) {
	const svc = "---\n---\nname: svc\nport: 80\n"
	for _, anchors := range []bool{false, true} {
		t.Run(map[bool]string{false: "anchors off", true: "anchors on"}[anchors], func(t *testing.T) {
			files := map[string]string{"svc.yml": svc}
			if anchors {
				files["@defs.yml"] = "defaults: &d\n  timeout: 30\n"
			}
			dir := createTestDir(t, files, nil)
			tree, err := NewTree(dir)
			assertNoError(t, err)
			_, err = tree.Marshal(&Options{EnableAnchors: anchors, Mode: ModeCanonical})
			assertErrorContains(t, err, "expected map for document 1, got 8")
		})
	}
}

func TestEnableAnchors_DottedAnchorNames(t *testing.T) {
	// b-later.yml is collected after a-local.yml, so the registry's last-wins
	// value is port 9. The alias in a-local.yml is defined in that file and
	// must keep port 2. c-cross.yml has no local definition and follows the registry.
	dir := createTestDir(t, map[string]string{
		"a-local.yml": `service: &base.cfg
  port: 2
got: *base.cfg
`,
		"b-later.yml": `base: &base.cfg
  port: 9
`,
		"c-cross.yml": `from_registry: *base.cfg
`,
	}, nil)

	opts := &Options{EnableAnchors: true, Mode: ModeCanonical}
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)

	local := getNestedMap(t, got, "got")
	if local["port"] != 2 {
		t.Errorf("local dotted anchor port = %v, want 2", local["port"])
	}
	cross := getNestedMap(t, got, "from_registry")
	if cross["port"] != 9 {
		t.Errorf("cross-file dotted anchor port = %v, want 9", cross["port"])
	}
	if opts.anchorPlugin == nil || !reflect.DeepEqual(opts.anchorPlugin.Used(), []string{"base.cfg"}) {
		used := []string(nil)
		if opts.anchorPlugin != nil {
			used = opts.anchorPlugin.Used()
		}
		t.Fatalf("Used = %v, want [base.cfg]", used)
	}
}

func TestEnableAnchors_MultiDocumentRedefinition(t *testing.T) {
	// Registry last-wins stores doc2 (source: doc2). An alias before that
	// redefinition must still see doc1, and an alias after it must see doc2.
	dir := createTestDir(t, map[string]string{
		"a-registry.yml": `item: &item
  source: registry
`,
		"b-redef.yml": `---
item: &item
  source: doc1
---
before: *item
item: &item
  source: doc2
after: *item
`,
	}, nil)

	got, err := packMap(t, dir, &Options{EnableAnchors: true, Mode: ModeCanonical})
	assertNoError(t, err)

	before := getNestedMap(t, got, "before")
	if before["source"] != "doc1" {
		t.Errorf("alias before redefinition source = %v, want doc1", before["source"])
	}
	after := getNestedMap(t, got, "after")
	if after["source"] != "doc2" {
		t.Errorf("alias after redefinition source = %v, want doc2", after["source"])
	}
}

func TestEnableAnchors_SyntaxErrorKeepsSourceLine(t *testing.T) {
	// The unclosed sequence is reported at the following line (line 4).
	// Prepending a 2-line anchor document plus "---" used to report line 7.
	const bad = "# header\n# still a header\nkey: [unclosed\n"
	with := createTestDir(t, map[string]string{
		"@defs.yml": "defaults: &d\n  timeout: 30\n",
		"bad.yml":   bad,
	}, nil)
	without := createTestDir(t, map[string]string{
		"bad.yml": bad,
	}, nil)

	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		t.Run(string(mode), func(t *testing.T) {
			errOn := marshalErr(t, with, true, mode)
			errOff := marshalErr(t, without, false, mode)
			const want = "bad.yml:4:"
			if !strings.Contains(errOn.Error(), want) {
				t.Errorf("anchors on reported %v, want %s", errOn, want)
			}
			if !strings.Contains(errOff.Error(), want) {
				t.Errorf("anchors off reported %v, want %s", errOff, want)
			}
		})
	}
}

func marshalErr(t *testing.T, dir string, anchors bool, mode Mode) error {
	t.Helper()
	tree, err := NewTree(dir)
	assertNoError(t, err)
	_, err = tree.Marshal(&Options{EnableAnchors: anchors, Mode: mode})
	if err == nil {
		t.Fatal("expected marshal error")
	}
	return err
}

func dumpNode(t *testing.T, node *yaml.Node) string {
	t.Helper()
	var buf bytes.Buffer
	dumper, err := yaml.NewDumper(&buf, yaml.WithIndent(2))
	if err != nil {
		t.Fatalf("NewDumper: %v", err)
	}
	if err := dumper.Dump(node); err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if err := dumper.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}
