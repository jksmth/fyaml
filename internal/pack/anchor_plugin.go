// Package filetree provides filesystem traversal for FYAML packing.
package pack

import (
	"fmt"
	"sort"
	"sync"

	"go.yaml.in/yaml/v4"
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
