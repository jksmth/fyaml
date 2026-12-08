package filetree

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/jksmth/fyaml/internal/logger"
	"github.com/jksmth/fyaml/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// anchorHintPolicy is the Alias-Data policy used when --enable-anchors is off.
// Aliases resolve against anchors defined earlier in the same document, which
// is go-yaml's ordinary document scope. An alias that is not in that document
// consults a name index of the pack and reports another file that defines it.
// The index is built once, on the first unknown alias, so a pack that already
// succeeds does not parse every file again.
type anchorHintPolicy struct {
	once  sync.Once
	build func() map[string][]string
	idx   map[string][]string
	built bool
}

func newAnchorHint(root *Node, opts *Options) *anchorHintPolicy {
	return &anchorHintPolicy{build: func() map[string][]string {
		return indexAnchorNames(root, opts)
	}}
}

func (h *anchorHintPolicy) index() map[string][]string {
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

// definingFile returns the last file other than current that defines name.
// Last among the other files matches the last-wins rule used when anchors
// are enabled. An empty result means no other file defines it.
func (h *anchorHintPolicy) definingFile(name, current string) string {
	var other string
	for _, file := range h.index()[name] {
		if file != current {
			other = file
		}
	}
	return other
}

// forFile returns a plugin that attributes unknown aliases to rel, a path
// relative to the pack directory. The path is captured per context so two
// files can be parsed without sharing a mutable "current file".
func (h *anchorHintPolicy) forFile(rel string) yaml.AliasDataPlugin {
	return anchorHintFile{h: h, file: rel}
}

// anchorHintPlugin is the per-file hint plugin, or nil when hints are off.
func anchorHintPlugin(opts *Options, n *Node) yaml.AliasDataPlugin {
	if opts == nil || opts.anchorHint == nil || n == nil {
		return nil
	}
	return opts.anchorHint.forFile(n.packRelPath(opts))
}

type anchorHintFile struct {
	h    *anchorHintPolicy
	file string
}

func (f anchorHintFile) NewAliasDataContext(yaml.AliasDataServices) (yaml.AliasDataContext, error) {
	return &anchorHintCtx{h: f.h, file: f.file, cur: map[string]*yaml.Node{}}, nil
}

type anchorHintCtx struct {
	h    *anchorHintPolicy
	file string
	cur  map[string]*yaml.Node
}

func (c *anchorHintCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *anchorHintCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *anchorHintCtx) EndDocument() error { return nil }

func (c *anchorHintCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
	if n, ok := c.cur[name]; ok {
		return n, true, nil
	}
	if c.h == nil {
		return nil, false, nil
	}
	if file := c.h.definingFile(name, c.file); file != "" {
		return nil, false, fmt.Errorf("unknown anchor %q in %s: it is defined in %s; cross-file anchors need --enable-anchors", name, c.file, file)
	}
	return nil, false, nil
}

// permissiveAnchors never fails: unknown aliases become null. It is used only
// to index anchor names across the tree in one pass, including anchors that
// appear after an alias the default parser would reject.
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
// log may be nil. The index is a second parse of files the pack also reads,
// so the caller passes a no-op logger and the pack parse reports directives.
var newAnchorIndexLoader = func(buf []byte, _ string, _ logger.Logger) (*yaml.Loader, error) {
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
		// Nop: decodeYAMLDocuments already reports directives for this file.
		// A rejected %YAML line is blanked and the file is parsed again so
		// anchors in a 1.2 document are still indexed.
		var docs []yaml.Node
		// A later syntax error stops the scan. Anchors from documents already
		// read stay in the index, matching the previous one-pass loader.
		_ = yamldirective.Accept(buf, rel, logger.Nop(), func(data []byte) error {
			docs = docs[:0]
			loader, err := newAnchorIndexLoader(data, rel, logger.Nop())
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

var (
	_ yaml.AliasDataPlugin  = anchorHintFile{}
	_ yaml.AliasDataContext = (*anchorHintCtx)(nil)
	_ yaml.AliasDataPlugin  = permissiveAnchors{}
	_ yaml.AliasDataContext = (*permissiveCtx)(nil)
)
