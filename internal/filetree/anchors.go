// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jksmth/fyaml/v2/internal/include"
	"go.yaml.in/yaml/v4"
)

const (
	anchorsDocument = "document"
	anchorsFile     = "file"
	anchorsFolder   = "folder"
	anchorsGlobal   = "global"
)

// anchorDef is one collected anchor and the place it was written.
type anchorDef struct {
	name string
	file string
	dir  string
	doc  int
	line int
	col  int
	node *yaml.Node
}

func (d anchorDef) loc() string {
	return fmt.Sprintf("%s:%d:%d", d.file, d.line, d.col)
}

// PackedAnchorLoc describes an anchor node in packed output, using the source
// file recorded during packing when that is known.
func PackedAnchorLoc(n *yaml.Node, opts *Options) string {
	if n == nil {
		return ""
	}
	file := ""
	if origins := opts.origins(); origins != nil {
		file = origins.files[n]
	}
	if file != "" {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return fmt.Sprintf("%d:%d", n.Line, n.Column)
}

func (r *anchorRegistry) hasSamePlace(def anchorDef) bool {
	for _, prev := range r.defs {
		if prev.name == def.name && prev.file == def.file && prev.line == def.line && prev.col == def.col {
			return true
		}
	}
	return false
}

// anchorRegistry stores every collected anchor. Lookup walks outward from the
// alias and uses the first level that defines the name.
type anchorRegistry struct {
	scope string
	defs  []anchorDef
}

// collectContext holds the context for anchor collection from a single file.
type collectContext struct {
	registry *anchorRegistry
	filePath string
	relPath  string
	doc      int
	opts     *Options
}

func (o *Options) anchorScope() string {
	if o == nil || o.Anchors == "" {
		return anchorsGlobal
	}
	return o.Anchors
}

func (o *Options) sharedAnchors() bool {
	scope := o.anchorScope()
	return scope == anchorsFile || scope == anchorsFolder || scope == anchorsGlobal
}

// collectAnchorsFromNode walks a yaml.Node tree and records every anchor.
func collectAnchorsFromNode(node *yaml.Node, ctx *collectContext) {
	if node == nil {
		return
	}

	if node.Anchor != "" {
		rel := ctx.relPath
		if rel == "" {
			rel = ctx.filePath
		}
		if origins := ctx.opts.origins(); origins != nil {
			if file, ok := origins.files[node]; ok && file != "" {
				rel = file
			}
		}
		def := anchorDef{
			name: node.Anchor,
			file: rel,
			dir:  anchorDir(rel),
			doc:  ctx.doc,
			line: node.Line,
			col:  node.Column,
			node: deepCopyNode(node, ctx.opts.origins()),
		}
		// Including the same file twice copies the same anchor node
		// (same name and source position). Count that as one definition.
		if !ctx.registry.hasSamePlace(def) {
			ctx.registry.defs = append(ctx.registry.defs, def)
		}
	}

	for _, child := range node.Content {
		collectAnchorsFromNode(child, ctx)
	}
}

func anchorDir(rel string) string {
	dir := path.Dir(filepath.ToSlash(rel))
	if dir == "" {
		return "."
	}
	return dir
}

// onAncestorChain reports whether defDir is aliasDir or a parent of it.
// A child folder is not on the chain: folder lookup searches outward only.
func onAncestorChain(aliasDir, defDir string) bool {
	if defDir == "" {
		defDir = "."
	}
	if aliasDir == "" {
		aliasDir = "."
	}
	if defDir == "." || defDir == aliasDir {
		return true
	}
	return strings.HasPrefix(aliasDir, defDir+"/")
}

func ancestorDirs(dir string) []string {
	if dir == "" {
		dir = "."
	}
	var out []string
	for {
		out = append(out, dir)
		if dir == "." {
			return out
		}
		parent := path.Dir(dir)
		if parent == dir || parent == "/" {
			out = append(out, ".")
			return out
		}
		dir = parent
	}
}

func sortAnchorDefs(defs []anchorDef) {
	sort.Slice(defs, func(i, j int) bool {
		if defs[i].file != defs[j].file {
			return defs[i].file < defs[j].file
		}
		if defs[i].line != defs[j].line {
			return defs[i].line < defs[j].line
		}
		return defs[i].col < defs[j].col
	})
}

func joinAnchorLocs(defs []anchorDef) string {
	locs := make([]string, len(defs))
	for i, def := range defs {
		locs[i] = def.loc()
	}
	switch len(locs) {
	case 0:
		return ""
	case 1:
		return locs[0]
	case 2:
		return locs[0] + " and " + locs[1]
	default:
		return strings.Join(locs[:len(locs)-1], ", ") + ", and " + locs[len(locs)-1]
	}
}

// ambiguousAnchorError reports an alias whose first matching level has more
// than one definition. The alias location is added when the parse error is formatted.
func ambiguousAnchorError(name string, defs []anchorDef) error {
	sortAnchorDefs(defs)
	return fmt.Errorf("anchor %q is ambiguous: defined at %s; rename one or define it closer to where it is used", name, joinAnchorLocs(defs))
}

func (r *anchorRegistry) matching(name string, keep func(anchorDef) bool) []anchorDef {
	var out []anchorDef
	for _, def := range r.defs {
		if def.name == name && keep(def) {
			out = append(out, def)
		}
	}
	return out
}

// resolve finds the definition an alias should use.
// The current document is handled by the caller. Search then checks other
// documents of the same file, the alias folder and its parents, and finally
// the rest of the tree when the scope is global. The first level that has the
// name wins. Two or more definitions at that level are an error.
func (r *anchorRegistry) resolve(name, aliasFile string, aliasDoc int) (anchorDef, bool, error) {
	if r == nil {
		return anchorDef{}, false, nil
	}
	scope := r.scope
	if scope == "" {
		scope = anchorsGlobal
	}
	if scope == anchorsDocument {
		return anchorDef{}, false, nil
	}

	sameFile := r.matching(name, func(def anchorDef) bool {
		return def.file == aliasFile && def.doc != aliasDoc
	})
	if len(sameFile) == 1 {
		return sameFile[0], true, nil
	}
	if len(sameFile) > 1 {
		return anchorDef{}, false, ambiguousAnchorError(name, sameFile)
	}
	if scope == anchorsFile {
		return anchorDef{}, false, nil
	}

	aliasDir := anchorDir(aliasFile)
	for _, dir := range ancestorDirs(aliasDir) {
		level := r.matching(name, func(def anchorDef) bool {
			if def.dir != dir || def.file == aliasFile {
				return false
			}
			return true
		})
		if len(level) == 1 {
			return level[0], true, nil
		}
		if len(level) > 1 {
			return anchorDef{}, false, ambiguousAnchorError(name, level)
		}
	}
	if scope == anchorsFolder {
		return anchorDef{}, false, nil
	}

	rest := r.matching(name, func(def anchorDef) bool {
		if def.file == aliasFile {
			return false
		}
		return !onAncestorChain(aliasDir, def.dir)
	})
	if len(rest) == 1 {
		return rest[0], true, nil
	}
	if len(rest) > 1 {
		return anchorDef{}, false, ambiguousAnchorError(name, rest)
	}
	return anchorDef{}, false, nil
}

// collectAnchorsFromTree walks the file tree and collects anchors from all files.
// Files that fail to parse are retried after more anchors are collected, so a
// cross-file alias can resolve once its definition has been seen.
// A reserved tag fails at once: a missing anchor would otherwise hide the reason.
// Include failures are left for the later pack pass, which reports the path and location.
func collectAnchorsFromTree(root *Node, opts *Options) (*anchorRegistry, error) {
	registry := &anchorRegistry{
		scope: opts.anchorScope(),
	}
	if opts.anchorDocs == nil {
		opts.anchorDocs = map[*yaml.Node]int{}
	}

	allYamlFiles := collectFileNodes(root)

	parseOpts := &Options{
		Logger:                 opts.Logger,
		Anchors:                opts.anchorScope(),
		EnableIncludes:         opts.EnableIncludes,
		Chroot:                 opts.Chroot,
		PackDir:                opts.PackDir,
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		YAMLVersion:            opts.YAMLVersion,
		collectingAnchors:      true,
		anchorRegistry:         registry,
		anchorDocs:             opts.anchorDocs,
		tagOrigins:             opts.origins(),
		Indent:                 opts.Indent,
		IndentLists:            opts.IndentLists,
		QuotePreference:        opts.QuotePreference,
		LineWidth:              opts.LineWidth,
	}

	successfullyParsed := make(map[string]bool)
	collectErr := make(map[string]error)

	for {
		progressMade := false

		for _, fileNode := range allYamlFiles {
			if successfullyParsed[fileNode.FullPath] {
				continue
			}

			documents, err := fileNode.decodeYAMLDocuments(parseOpts)
			if err != nil {
				if errors.As(err, new(*ReservedTagError)) {
					return nil, err
				}
				collectErr[fileNode.FullPath] = err
				continue
			}

			if parseOpts.EnableIncludes {
				documents, err = fileNode.processIncludesForDocuments(documents, parseOpts)
				if err != nil {
					if errors.As(err, new(*ReservedTagError)) {
						return nil, err
					}
					collectErr[fileNode.FullPath] = err
					continue
				}
			}

			ctx := &collectContext{
				registry: registry,
				filePath: fileNode.FullPath,
				relPath:  fileNode.packRelPath(opts),
				opts:     opts,
			}
			for _, doc := range documents {
				ctx.doc = opts.anchorDocs[doc]
				collectAnchorsFromNode(doc, ctx)
			}
			successfullyParsed[fileNode.FullPath] = true
			progressMade = true
		}

		if !progressMade {
			break
		}
	}

	for _, fileNode := range allYamlFiles {
		if successfullyParsed[fileNode.FullPath] {
			continue
		}
		// An unknown or ambiguous alias is reported later as a located anchor error.
		// Do not warn that the YAML may be invalid when the only problem is scope.
		if isAnchorLookupError(collectErr[fileNode.FullPath]) {
			continue
		}
		// An include failure is reported later with the include path and location.
		// Collection retries the same include and would otherwise warn that the
		// YAML may have unresolved aliases or be invalid.
		var includeErr *include.Error
		if errors.As(collectErr[fileNode.FullPath], &includeErr) {
			continue
		}
		opts.log().Warnf("Failed to collect anchors from %s (may have unresolved aliases or invalid YAML)", fileNode.FullPath)
	}

	// Collection parses with permissiveAnchors, which turns an alias whose
	// anchor is in another file into null. An anchor whose value contains that
	// alias is therefore stored with null in place of the alias. Re-read every
	// file with the real registry now that every anchor is known, and replace
	// the stored nodes. Repeat so a chain resolves even when a later file is
	// refreshed before the anchor it aliases.
	if err := refreshCollectedAnchors(allYamlFiles, registry, opts, parseOpts); err != nil {
		return nil, err
	}

	return registry, nil
}

// refreshCollectedAnchors re-parses collected files with the completed registry
// and stores a fresh copy of each anchor node. Collection itself keeps
// permissiveAnchors so a file can still contribute anchors when an alias is
// unresolved. The stored copy is what a later file receives when it aliases
// that anchor, so nested aliases must be resolved before packing.
func refreshCollectedAnchors(files []*Node, registry *anchorRegistry, opts, parseOpts *Options) error {
	if registry == nil || len(registry.defs) == 0 {
		return nil
	}
	refreshOpts := *parseOpts
	refreshOpts.collectingAnchors = false
	refreshOpts.Logger = nil
	refreshOpts.anchorRegistry = registry
	refreshOpts.anchorPlugin = nil

	// A chain of N anchors needs at most N refresh passes when files are
	// walked in reverse dependency order.
	for pass := 0; pass < len(registry.defs)+1; pass++ {
		for _, fileNode := range files {
			documents, err := fileNode.decodeYAMLDocuments(&refreshOpts)
			if err != nil {
				if errors.As(err, new(*ReservedTagError)) {
					return err
				}
				continue
			}
			if refreshOpts.EnableIncludes {
				documents, err = fileNode.processIncludesForDocuments(documents, &refreshOpts)
				if err != nil {
					if errors.As(err, new(*ReservedTagError)) {
						return err
					}
					continue
				}
			}
			ctx := &collectContext{
				registry: registry,
				filePath: fileNode.FullPath,
				relPath:  fileNode.packRelPath(opts),
				opts:     opts,
			}
			for _, doc := range documents {
				ctx.doc = opts.anchorDocs[doc]
				replaceCollectedAnchors(doc, ctx)
			}
		}
	}
	return nil
}

// replaceCollectedAnchors stores a new copy of each anchor already in the registry.
func replaceCollectedAnchors(node *yaml.Node, ctx *collectContext) {
	if node == nil {
		return
	}
	if node.Anchor != "" {
		rel := ctx.relPath
		if rel == "" {
			rel = ctx.filePath
		}
		if origins := ctx.opts.origins(); origins != nil {
			if file, ok := origins.files[node]; ok && file != "" {
				rel = file
			}
		}
		for i := range ctx.registry.defs {
			def := &ctx.registry.defs[i]
			if def.name == node.Anchor && def.file == rel && def.line == node.Line && def.col == node.Column {
				def.node = deepCopyNode(node, ctx.opts.origins())
				break
			}
		}
	}
	for _, child := range node.Content {
		replaceCollectedAnchors(child, ctx)
	}
}

// deepCopyNode creates a deep copy of a yaml.Node. origins is updated for the copy.
// Alias pointers are remapped onto the copy so the result is self-contained.
func deepCopyNode(node *yaml.Node, origins *tagOrigins) *yaml.Node {
	return copyNode(node, origins, map[*yaml.Node]*yaml.Node{})
}

func copyNode(node *yaml.Node, origins *tagOrigins, copies map[*yaml.Node]*yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if copied, ok := copies[node]; ok {
		return copied
	}

	copied := *node
	copies[node] = &copied
	origins.copy(&copied, node)

	if node.Content != nil {
		copied.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			copied.Content[i] = copyNode(child, origins, copies)
		}
	}
	if node.Alias != nil {
		copied.Alias = copyNode(node.Alias, origins, copies)
	}

	return &copied
}
