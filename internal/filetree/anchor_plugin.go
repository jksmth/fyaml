// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"sort"
	"sync"

	"go.yaml.in/yaml/v4"
)

// fyamlAnchors is fyaml's Alias-Data plugin for cross-file anchors.
//
// Resolution order matches the previous text-prepend behavior:
// anchors defined earlier in the current document, then earlier documents
// in the same file, then the tree-wide registry (last definition wins).
// Registry nodes are returned as-is: no dump, re-parse, or copy.
// Each registry lookup is recorded so callers can see which shared anchors
// were actually used.
type fyamlAnchors struct {
	registry *anchorRegistry
	mu       sync.Mutex
	used     map[string]int
}

func newFyamlAnchors(reg *anchorRegistry) *fyamlAnchors {
	return &fyamlAnchors{registry: reg, used: map[string]int{}}
}

func (p *fyamlAnchors) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return &fyamlAnchorCtx{
		p:     p,
		cur:   map[string]*yaml.Node{},
		prior: map[string]*yaml.Node{},
	}, nil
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

func (c *fyamlAnchorCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	if n, ok := c.prior[name]; ok {
		return n, true, nil
	}
	if c.p.registry != nil {
		if n, ok := c.p.registry.anchors[name]; ok {
			c.p.mu.Lock()
			c.p.used[name]++
			c.p.mu.Unlock()
			return n, true, nil
		}
	}
	// Not found: the host reports "unknown anchor".
	return nil, false, nil
}

// anchorPlugin returns the plugin for opts, creating it once per Options.
// The registry pointer is refreshed on each call so a replaced registry is visible.
// opts must be non-nil.
func anchorPlugin(opts *Options) yaml.AliasDataPlugin {
	if opts.anchorPlugin == nil {
		opts.anchorPlugin = newFyamlAnchors(opts.anchorRegistry)
	}
	opts.anchorPlugin.registry = opts.anchorRegistry
	return opts.anchorPlugin
}

var (
	_ yaml.AliasDataPlugin  = (*fyamlAnchors)(nil)
	_ yaml.AliasDataContext = (*fyamlAnchorCtx)(nil)
)
