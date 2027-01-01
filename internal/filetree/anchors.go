// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"errors"

	"go.yaml.in/yaml/v4"
)

// anchorRegistry stores collected anchors from all files.
// Anchors are keyed by anchor name. Implements "last wins" policy for duplicates.
type anchorRegistry struct {
	anchors map[string]*yaml.Node // anchor name -> anchor node (last wins)
}

// collectContext holds the context for anchor collection from a single file.
type collectContext struct {
	registry *anchorRegistry
	filePath string
	opts     *Options // For logging warnings
}

// collectAnchorsFromNode recursively walks a yaml.Node tree and collects all anchors.
// Nodes with the Anchor field set are stored in the registry.
// Implements "last wins" policy: since files are processed in deterministic order,
// if an anchor already exists, the current file is later and replaces it.
func collectAnchorsFromNode(node *yaml.Node, ctx *collectContext) {
	if node == nil {
		return
	}

	if node.Anchor != "" {
		// Log warning if anchor already exists (last wins)
		if _, exists := ctx.registry.anchors[node.Anchor]; exists {
			ctx.opts.log().Warnf("Anchor '%s' in %s replaces existing definition (last wins)",
				node.Anchor, ctx.filePath)
		}

		ctx.registry.anchors[node.Anchor] = deepCopyNode(node, ctx.opts.origins())
	}

	for _, child := range node.Content {
		collectAnchorsFromNode(child, ctx)
	}
}

// collectAnchorsFromTree walks the file tree and collects anchors from all files.
// Uses an incremental approach: parses files that succeed, collects their anchors,
// then retries failed files with those anchors available through the alias-data
// plugin. Continues until no progress is made, supporting any depth of
// cross-file anchor dependencies.
// Files are processed in deterministic order (from filetree's sorted structure),
// so "last wins" policy is automatic - later files replace earlier anchor definitions.
// Files that fail to parse after all passes are logged as warnings, except that a
// reserved tag fails at once: a missing anchor would otherwise hide the reason.
func collectAnchorsFromTree(root *Node, opts *Options) (*anchorRegistry, error) {
	registry := &anchorRegistry{
		anchors: make(map[string]*yaml.Node),
	}

	allYamlFiles := collectFileNodes(root)

	// Create parse options with cross-file anchors enabled
	// The registry starts empty and grows as anchors are collected
	// Also enable includes if they're enabled, so anchors in included files are collected
	parseOpts := &Options{
		Logger:                 opts.Logger,
		EnableAnchors:          true,
		EnableIncludes:         opts.EnableIncludes,
		Chroot:                 opts.Chroot,
		PackDir:                opts.PackDir,
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		YAMLVersion:            opts.YAMLVersion,
		collectingAnchors:      true,
		anchorRegistry:         registry,
		tagOrigins:             opts.origins(),
		Indent:                 opts.Indent,
		CompactSeqIndent:       opts.CompactSeqIndent,
		QuotePreference:        opts.QuotePreference,
		LineWidth:              opts.LineWidth,
	}

	// Track which files have been successfully parsed
	successfullyParsed := make(map[string]bool)

	// Keep trying until no progress - handles any nesting depth
	for {
		progressMade := false

		// Iterate in deterministic order (maintains "last wins" policy)
		for _, fileNode := range allYamlFiles {
			if successfullyParsed[fileNode.FullPath] {
				continue
			}

			documents, err := fileNode.decodeYAMLDocuments(parseOpts)
			if err != nil {
				if errors.As(err, new(*ReservedTagError)) {
					return nil, err
				}
				continue // Will retry in next pass
			}

			// Process includes if enabled, so anchors in included files are collected
			if parseOpts.EnableIncludes {
				documents, err = fileNode.processIncludesForDocuments(documents, parseOpts)
				if err != nil {
					if errors.As(err, new(*ReservedTagError)) {
						return nil, err
					}
					continue // Will retry in next pass
				}
			}

			ctx := &collectContext{
				registry: registry,
				filePath: fileNode.FullPath,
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

	// Log warnings for files that failed to parse (likely have unresolvable aliases)
	for _, fileNode := range allYamlFiles {
		if !successfullyParsed[fileNode.FullPath] {
			opts.log().Warnf("Failed to collect anchors from %s (may have unresolved aliases or invalid YAML)", fileNode.FullPath)
		}
	}

	return registry, nil
}

// deepCopyNode creates a deep copy of a yaml.Node. origins is updated for the copy.
func deepCopyNode(node *yaml.Node, origins *tagOrigins) *yaml.Node {
	if node == nil {
		return nil
	}

	// Shallow copy all fields (Alias pointer is copied as-is; will be resolved by yaml.v4)
	copy := *node
	origins.copy(&copy, node)

	// Deep copy content, preserving nil vs empty slice distinction
	if node.Content != nil {
		copy.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			copy.Content[i] = deepCopyNode(child, origins)
		}
	}

	return &copy
}
