package pack

import (
	"bytes"
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/yamldirective"
	"go.yaml.in/yaml/v4"
	"io"
	"sort"
	"sync"
)

// fyamlAnchors is fyaml's Alias-Data plugin for shared anchors.
//
// Resolution order:
//   - anchors defined earlier in the current document
//   - other documents of the same file, when the scope is file, folder, or global
//   - the alias file's folder, then each parent folder, when the scope is folder or global
//   - anywhere else in the tree, when the scope is global
//
// The first level that has the name wins. Two definitions at that level are an error.
// Registry nodes are returned as-is: no dump, re-parse, or copy.
// Each registry lookup is recorded so callers can see which shared anchors
// were actually used.
type fyamlAnchors struct {
	registry *AnchorRegistry
	scope    string
	mu       sync.Mutex
	used     map[string]int
}

func newFyamlAnchors(reg *AnchorRegistry, scope string) *fyamlAnchors {
	return &fyamlAnchors{registry: reg, scope: scope, used: map[string]int{}}
}

func (p *fyamlAnchors) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return p.contextFor(""), nil
}

func (p *fyamlAnchors) contextFor(file string) *fyamlAnchorCtx {
	return &fyamlAnchorCtx{
		p:    p,
		file: file,
		doc:  -1,
		cur:  map[string]*yaml.Node{},
	}
}

// Used returns the registry anchor names referenced so far, sorted.
func (p *fyamlAnchors) Used() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.used))
	for k := range p.used {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type fyamlAnchorCtx struct {
	p    *fyamlAnchors
	file string
	doc  int
	cur  map[string]*yaml.Node
}

func (c *fyamlAnchorCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	c.doc++
	return nil
}

func (c *fyamlAnchorCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *fyamlAnchorCtx) EndDocument() error {
	return nil
}

func (c *fyamlAnchorCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	if c.p != nil && c.p.registry != nil {
		def, ok, err := c.p.registry.resolve(name, c.file, c.doc)
		if err != nil {
			return nil, false, err
		}
		if ok {
			c.p.mu.Lock()
			c.p.used[name]++
			c.p.mu.Unlock()
			return def.node, true, nil
		}
	}
	if err := c.unresolvedAnchor(name); err != nil {
		return nil, false, err
	}
	return nil, false, nil
}

// unresolvedAnchor explains an alias that the current scope cannot see.
// The hint names the smallest wider scope that can see a definition.
func (c *fyamlAnchorCtx) unresolvedAnchor(name string) error {
	if c.p == nil || c.p.registry == nil || c.file == "" {
		return nil
	}
	scope := c.p.scope
	if scope == "" {
		scope = anchorsGlobal
	}
	if scope == anchorsGlobal || scope == anchorsDocument {
		return nil
	}
	var sameFile, nearer, elsewhere *anchorDef
	aliasDir := anchorDir(c.file)
	for i := range c.p.registry.defs {
		def := c.p.registry.defs[i]
		if def.name != name {
			continue
		}
		copied := def
		if def.file == c.file && def.doc != c.doc {
			sameFile = &copied
			continue
		}
		if def.file == c.file {
			continue
		}
		if onAncestorChain(aliasDir, def.dir) {
			nearer = &copied
			continue
		}
		elsewhere = &copied
	}
	if scope == anchorsFile && sameFile != nil {
		return fmt.Errorf("unknown anchor %q in %s: it is defined in an earlier document of the same file (%s); use --anchors file", name, c.file, sameFile.loc())
	}
	if nearer != nil {
		return fmt.Errorf("unknown anchor %q in %s: it is defined in %s; use --anchors folder or --anchors global", name, c.file, nearer.file)
	}
	if elsewhere != nil {
		return fmt.Errorf("unknown anchor %q in %s: it is defined in %s; use --anchors global", name, c.file, elsewhere.file)
	}
	if sameFile != nil {
		return fmt.Errorf("unknown anchor %q in %s: it is defined in an earlier document of the same file (%s); use --anchors file", name, c.file, sameFile.loc())
	}
	return nil
}

// scopedAnchorFile is a per-file plugin so lookup knows which file holds the alias.
type scopedAnchorFile struct {
	p    *fyamlAnchors
	file string
}

func (f scopedAnchorFile) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return f.p.contextFor(f.file), nil
}

// AnchorPlugin returns the plugin for opts, creating it once per Options.
// The registry pointer is refreshed on each call so a replaced registry is visible.
// opts must be non-nil.
func AnchorPlugin(opts *Options) *fyamlAnchors {
	if opts.AnchorPlugin == nil {
		opts.AnchorPlugin = newFyamlAnchors(anchorRegistryOf(opts), opts.AnchorScope())
	}
	anchorPluginOf(opts).registry = anchorRegistryOf(opts)
	anchorPluginOf(opts).scope = opts.AnchorScope()
	return anchorPluginOf(opts)
}

func AnchorPluginForFile(opts *Options, n *Node) yaml.AliasDataPlugin {
	p := AnchorPlugin(opts)
	if n == nil {
		return p
	}
	return scopedAnchorFile{p: p, file: n.packRelPath(opts)}
}

var (
	_ yaml.AliasDataPlugin  = (*fyamlAnchors)(nil)
	_ yaml.AliasDataContext = (*fyamlAnchorCtx)(nil)
	_ yaml.AliasDataPlugin  = scopedAnchorFile{}
)

// AnchorHintPolicy is the Alias-Data policy used when anchors stay document-scoped.
// Aliases resolve against anchors defined earlier in the same document, which
// is go-yaml's ordinary document scope. An alias that is not in that document
// consults a name index of the pack and reports another file that defines it.
// The index is built once, on the first unknown alias, so a pack that already
// succeeds does not parse every file again.
type AnchorHintPolicy struct {
	once  sync.Once
	build func() map[string][]string
	idx   map[string][]string
	built bool
}

func newAnchorHint(root *Node, opts *Options) *AnchorHintPolicy {
	return &AnchorHintPolicy{build: func() map[string][]string {
		return indexAnchorNames(root, opts)
	}}
}

func (h *AnchorHintPolicy) index() map[string][]string {
	h.once.Do(func() {
		h.built = true
		if h.build != nil {
			h.idx = h.build()
		}
		if h.idx == nil {
			h.idx = map[string][]string{}
		}
	})
	return h.idx
}

// definingFile returns the file the suggested scope would resolve to.
// Search uses the same nearest-first order as lookup: the alias folder, then
// each parent folder, then anywhere else. At one level the last file is named.
// An empty result means no other file defines it.
func (h *AnchorHintPolicy) definingFile(name, current string) string {
	files := h.index()[name]
	aliasDir := anchorDir(current)
	for _, dir := range ancestorDirs(aliasDir) {
		var other string
		for _, file := range files {
			if file != current && anchorDir(file) == dir {
				other = file
			}
		}
		if other != "" {
			return other
		}
	}
	var other string
	for _, file := range files {
		if file != current && !onAncestorChain(aliasDir, anchorDir(file)) {
			other = file
		}
	}
	return other
}

// forFile returns a plugin that attributes unknown aliases to rel, a path
// relative to the pack directory. The path is captured per context so two
// files can be parsed without sharing a mutable "current file".
func (h *AnchorHintPolicy) forFile(rel string) yaml.AliasDataPlugin {
	return AnchorHintFile{h: h, file: rel}
}

// AnchorHintPlugin is the per-file hint plugin, or nil when hints are off.
func AnchorHintPlugin(opts *Options, n *Node) yaml.AliasDataPlugin {
	if opts == nil || opts.AnchorHint == nil || n == nil {
		return nil
	}
	return anchorHintOf(opts).forFile(n.packRelPath(opts))
}

type AnchorHintFile struct {
	h    *AnchorHintPolicy
	file string
}

func (f AnchorHintFile) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return &AnchorHintCtx{h: f.h, file: f.file, cur: map[string]*yaml.Node{}, prior: map[string]*yaml.Node{}}, nil
}

type AnchorHintCtx struct {
	h          *AnchorHintPolicy
	file       string
	cur, prior map[string]*yaml.Node
}

func (c *AnchorHintCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *AnchorHintCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *AnchorHintCtx) EndDocument() error {
	if c.prior == nil {
		c.prior = map[string]*yaml.Node{}
	}
	for name, n := range c.cur {
		c.prior[name] = n
	}
	return nil
}

func (c *AnchorHintCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	if n, ok := c.prior[name]; ok {
		return nil, false, earlierDocumentAnchorError(name, c.file, n)
	}
	if c.h == nil {
		return nil, false, nil
	}
	if file := c.h.definingFile(name, c.file); file != "" {
		return nil, false, fmt.Errorf("unknown anchor %q in %s: it is defined in %s; %s", name, c.file, file, c.h.suggestion(name, c.file))
	}
	return nil, false, nil
}

// earlierDocumentAnchorError reports an alias whose anchor is in a previous
// document of the same file. Folder scope shares those documents only in an @ file.
func earlierDocumentAnchorError(name, file string, n *yaml.Node) error {
	suggestion := "use --anchors file"
	line, col := 0, 0
	if n != nil {
		line, col = n.Line, n.Column
	}
	return fmt.Errorf("unknown anchor %q in %s: it is defined in an earlier document of the same file (%s:%d:%d); %s", name, file, file, line, col, suggestion)
}

// permissiveAnchors never fails: unknown aliases become null. Collection uses
// it so a file can contribute anchors even when an alias is not resolved yet.
// After every anchor is known, collectAnchorsFromTree re-reads each file with
// the real registry and replaces those stored nodes. Name indexing also uses
// this plugin, and it only records anchor names.
type permissiveAnchors struct{}

func (permissiveAnchors) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return &permissiveCtx{cur: map[string]*yaml.Node{}}, nil
}

type permissiveCtx struct{ cur map[string]*yaml.Node }

func (c *permissiveCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *permissiveCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *permissiveCtx) EndDocument() error { return nil }

func (c *permissiveCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, true, nil
}

// newAnchorIndexLoader parses one file while indexing anchor names.
// Tests replace it to cover a loader that fails to start.
var newAnchorIndexLoader = func(buf []byte) (*yaml.Loader, error) {
	return yaml.NewLoader(bytes.NewReader(buf), yaml.WithPlugin(permissiveAnchors{}))
}

// indexAnchorNames parses every YAML file once and records anchor names in
// the order files are walked. A file that cannot be read or parsed is skipped
// so the caller still reports the original unknown-anchor error.
func indexAnchorNames(root *Node, opts *Options) map[string][]string {
	idx := map[string][]string{}
	if root == nil {
		return idx
	}
	for _, f := range collectFileNodes(root) {
		buf, err := f.readPackFile(opts)
		if err != nil || buf == nil {
			continue
		}
		rel := f.packRelPath(opts)
		// A %YAML 1.x line is blanked and the file is parsed again. A later
		// syntax error keeps anchors from documents already read.
		var docs []yaml.Node
		_ = yamldirective.Accept(buf, rel, nil, func(data []byte) error {
			docs = docs[:0]
			loader, err := newAnchorIndexLoader(data)
			if err != nil {
				return err
			}
			for {
				var doc yaml.Node
				if err := loader.Load(&doc); err != nil {
					if err == io.EOF {
						return nil
					}
					return err
				}
				docs = append(docs, doc)
			}
		})
		for i := range docs {
			walkAnchors(&docs[i], func(name string) {
				idx[name] = append(idx[name], rel)
			})
		}
	}
	return idx
}

func walkAnchors(n *yaml.Node, fn func(string)) {
	if n == nil || fn == nil {
		return
	}
	if n.Anchor != "" {
		fn(n.Anchor)
	}
	for _, child := range n.Content {
		walkAnchors(child, fn)
	}
}

// suggestion names the --anchors value that would make the definition visible.
// Folder scope is enough when another file in the alias folder or a parent
// folder defines the name. A definition outside that chain needs global scope.
func (h *AnchorHintPolicy) suggestion(name, aliasFile string) string {
	if h == nil {
		return "use --anchors global"
	}
	file := h.definingFile(name, aliasFile)
	if file != "" && onAncestorChain(anchorDir(aliasFile), anchorDir(file)) {
		return "use --anchors folder or --anchors global"
	}
	return "use --anchors global"
}

var (
	_ yaml.AliasDataPlugin  = AnchorHintFile{}
	_ yaml.AliasDataContext = (*AnchorHintCtx)(nil)
	_ yaml.AliasDataPlugin  = permissiveAnchors{}
	_ yaml.AliasDataContext = (*permissiveCtx)(nil)
)
