// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	anchorsDocument = "document"
	anchorsFolder   = "folder"
	anchorsGlobal   = "global"
)

// anchorDef is one collected anchor and the place it was written.
type anchorDef struct {
	name   string
	file   string
	dir    string
	line   int
	col    int
	atFile bool
	node   *yaml.Node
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

// anchorRegistry stores collected anchors from the pack.
// Global scope keeps one definition per name. Folder scope keeps every @-file
// definition and picks the nearest one that is in scope.
type anchorRegistry struct {
	scope string
	defs  []anchorDef
}

// collectContext holds the context for anchor collection from a single file.
type collectContext struct {
	registry *anchorRegistry
	filePath string
	relPath  string
	opts     *Options
}

func (o *Options) anchorScope() string {
	if o == nil || o.Anchors == "" {
		return anchorsDocument
	}
	return o.Anchors
}

func (o *Options) sharedAnchors() bool {
	scope := o.anchorScope()
	return scope == anchorsFolder || scope == anchorsGlobal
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
			name:   node.Anchor,
			file:   rel,
			dir:    anchorDir(rel),
			line:   node.Line,
			col:    node.Column,
			atFile: isAtFile(rel),
			node:   deepCopyNode(node, ctx.opts.origins()),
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

func isAtFile(rel string) bool {
	base := path.Base(filepath.ToSlash(rel))
	return strings.HasPrefix(base, "@")
}

func anchorDir(rel string) string {
	dir := path.Dir(filepath.ToSlash(rel))
	if dir == "" {
		return "."
	}
	return dir
}

func folderVisible(defDir, aliasDir string) bool {
	if defDir == "." || defDir == "" {
		return true
	}
	if aliasDir == defDir {
		return true
	}
	return strings.HasPrefix(aliasDir, defDir+"/")
}

func folderDepth(dir string) int {
	if dir == "." || dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// checkDuplicates reports a name defined twice in one scope.
// Global: any second definition in the tree is an error.
// Folder: two @-file definitions of the same name in the same folder are an error.
func (r *anchorRegistry) checkDuplicates() error {
	if r == nil {
		return nil
	}
	switch r.scope {
	case anchorsGlobal:
		seen := map[string]anchorDef{}
		for _, def := range r.defs {
			if prev, ok := seen[def.name]; ok {
				return fmt.Errorf("anchor %q is defined more than once: %s and %s", def.name, prev.loc(), def.loc())
			}
			seen[def.name] = def
		}
	case anchorsFolder:
		seen := map[string]anchorDef{}
		for _, def := range r.defs {
			if !def.atFile {
				continue
			}
			key := def.name + "\x00" + def.dir
			if prev, ok := seen[key]; ok {
				return fmt.Errorf("anchor %q is defined more than once: %s and %s", def.name, prev.loc(), def.loc())
			}
			seen[key] = def
		}
	}
	return nil
}

// lookup returns the shared definition visible from aliasFile, if any.
func (r *anchorRegistry) lookup(name, aliasFile string) (anchorDef, bool) {
	if r == nil {
		return anchorDef{}, false
	}
	switch r.scope {
	case anchorsGlobal:
		for _, def := range r.defs {
			if def.name == name {
				return def, true
			}
		}
	case anchorsFolder:
		aliasDir := anchorDir(aliasFile)
		var best anchorDef
		found := false
		for _, def := range r.defs {
			if def.name != name || !def.atFile || !folderVisible(def.dir, aliasDir) {
				continue
			}
			if !found || folderDepth(def.dir) > folderDepth(best.dir) {
				best = def
				found = true
			}
		}
		return best, found
	}
	return anchorDef{}, false
}

// collectAnchorsFromTree walks the file tree and collects anchors from all files.
// Files that fail to parse are retried after more anchors are collected, so a
// cross-file alias can resolve once its definition has been seen.
// A reserved tag fails at once: a missing anchor would otherwise hide the reason.
func collectAnchorsFromTree(root *Node, opts *Options) (*anchorRegistry, error) {
	registry := &anchorRegistry{
		scope: opts.anchorScope(),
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
				collectAnchorsFromNode(doc, ctx)
			}
			successfullyParsed[fileNode.FullPath] = true
			progressMade = true
		}

		if !progressMade {
			break
		}
	}

	if err := registry.checkDuplicates(); err != nil {
		return nil, err
	}

	for _, fileNode := range allYamlFiles {
		if successfullyParsed[fileNode.FullPath] {
			continue
		}
		// An unknown alias is reported later as a located anchor error.
		// Do not warn that the YAML may be invalid when the only problem is scope.
		if isUnknownAnchorError(collectErr[fileNode.FullPath]) {
			continue
		}
		opts.log().Warnf("Failed to collect anchors from %s (may have unresolved aliases or invalid YAML)", fileNode.FullPath)
	}

	return registry, nil
}

// deepCopyNode creates a deep copy of a yaml.Node. origins is updated for the copy.
func deepCopyNode(node *yaml.Node, origins *tagOrigins) *yaml.Node {
	if node == nil {
		return nil
	}

	copy := *node
	origins.copy(&copy, node)

	if node.Content != nil {
		copy.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			copy.Content[i] = deepCopyNode(child, origins)
		}
	}

	return &copy
}
