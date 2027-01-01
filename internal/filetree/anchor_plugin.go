// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"sort"
	"sync"

	"go.yaml.in/yaml/v4"
)

// fyamlAnchors is fyaml's Alias-Data plugin for shared anchors.
//
// Resolution order:
//   - anchors defined earlier in the current document
//   - earlier documents in the same file, when the scope shares them
//     (global always; folder only for an @ file)
//   - the scoped registry (global: the tree; folder: nearest visible @ file)
//
// Registry nodes are returned as-is: no dump, re-parse, or copy.
// Each registry lookup is recorded so callers can see which shared anchors
// were actually used.
type fyamlAnchors struct {
	registry *anchorRegistry
	scope    string
	mu       sync.Mutex
	used     map[string]int
}

func newFyamlAnchors(reg *anchorRegistry, scope string) *fyamlAnchors {
	return &fyamlAnchors{registry: reg, scope: scope, used: map[string]int{}}
}

func (p *fyamlAnchors) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return p.contextFor("", false), nil
}

func (p *fyamlAnchors) contextFor(file string, atFile bool) *fyamlAnchorCtx {
	return &fyamlAnchorCtx{
		p:      p,
		file:   file,
		atFile: atFile,
		cur:    map[string]*yaml.Node{},
		prior:  map[string]*yaml.Node{},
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
	p          *fyamlAnchors
	file       string
	atFile     bool
	cur, prior map[string]*yaml.Node
}

func (c *fyamlAnchorCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *fyamlAnchorCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *fyamlAnchorCtx) EndDocument() error {
	for k, v := range c.cur {
		c.prior[k] = v
	}
	return nil
}

func (c *fyamlAnchorCtx) sharePrior() bool {
	if c.p == nil {
		return false
	}
	if c.p.scope == anchorsGlobal {
		return true
	}
	return c.p.scope == anchorsFolder && c.atFile
}

func (c *fyamlAnchorCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	if c.sharePrior() {
		if n, ok := c.prior[name]; ok {
			return n, true, nil
		}
	}
	if c.p != nil && c.p.registry != nil {
		if def, ok := c.p.registry.lookup(name, c.file); ok {
			c.p.mu.Lock()
			c.p.used[name]++
			c.p.mu.Unlock()
			return def.node, true, nil
		}
	}
	return nil, false, nil
}

// scopedAnchorFile is a per-file plugin so folder lookup knows which file
// holds the alias.
type scopedAnchorFile struct {
	p      *fyamlAnchors
	file   string
	atFile bool
}

func (f scopedAnchorFile) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return f.p.contextFor(f.file, f.atFile), nil
}

// anchorPlugin returns the plugin for opts, creating it once per Options.
// The registry pointer is refreshed on each call so a replaced registry is visible.
// opts must be non-nil.
func anchorPlugin(opts *Options) *fyamlAnchors {
	if opts.anchorPlugin == nil {
		opts.anchorPlugin = newFyamlAnchors(opts.anchorRegistry, opts.anchorScope())
	}
	opts.anchorPlugin.registry = opts.anchorRegistry
	opts.anchorPlugin.scope = opts.anchorScope()
	return opts.anchorPlugin
}

func anchorPluginForFile(opts *Options, n *Node) yaml.AliasDataPlugin {
	p := anchorPlugin(opts)
	if n == nil {
		return p
	}
	rel := n.packRelPath(opts)
	return scopedAnchorFile{p: p, file: rel, atFile: isAtFile(rel)}
}

var (
	_ yaml.AliasDataPlugin  = (*fyamlAnchors)(nil)
	_ yaml.AliasDataContext = (*fyamlAnchorCtx)(nil)
	_ yaml.AliasDataPlugin  = scopedAnchorFile{}
)
