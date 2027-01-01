package filetree

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/jksmth/fyaml/v2/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// anchorHintPolicy is the Alias-Data policy used when anchors stay document-scoped.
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

// definingFile returns the file the suggested scope would resolve to.
// Search uses the same nearest-first order as lookup: the alias folder, then
// each parent folder, then anywhere else. At one level the last file is named.
// An empty result means no other file defines it.
func (h *anchorHintPolicy) definingFile(name, current string) string {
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
	return &anchorHintCtx{h: f.h, file: f.file, cur: map[string]*yaml.Node{}, prior: map[string]*yaml.Node{}}, nil
}

type anchorHintCtx struct {
	h          *anchorHintPolicy
	file       string
	cur, prior map[string]*yaml.Node
}

func (c *anchorHintCtx) BeginDocument() error {
	c.cur = map[string]*yaml.Node{}
	return nil
}

func (c *anchorHintCtx) DefineAnchor(name string, n *yaml.Node) error {
	c.cur[name] = n
	return nil
}

func (c *anchorHintCtx) EndDocument() error {
	if c.prior == nil {
		c.prior = map[string]*yaml.Node{}
	}
	for name, n := range c.cur {
		c.prior[name] = n
	}
	return nil
}

func (c *anchorHintCtx) ResolveAlias(name string) (*yaml.Node, bool, error) {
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
func (h *anchorHintPolicy) suggestion(name, aliasFile string) string {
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
	_ yaml.AliasDataPlugin  = anchorHintFile{}
	_ yaml.AliasDataContext = (*anchorHintCtx)(nil)
	_ yaml.AliasDataPlugin  = permissiveAnchors{}
	_ yaml.AliasDataContext = (*permissiveCtx)(nil)
)
