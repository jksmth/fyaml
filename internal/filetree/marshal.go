// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/logger"
)

// Mode controls the marshaling behavior.
type Mode string

const (
	// ModeCanonical produces canonical output with sorted keys and no comments (default).
	ModeCanonical Mode = "canonical"
	// ModePreserve preserves authored key order and comments.
	ModePreserve Mode = "preserve"
)

// MergeStrategy controls how maps are merged when multiple files contribute to the same key.
type MergeStrategy string

const (
	// MergeShallow uses "last wins" behavior - later values completely replace earlier ones (default).
	MergeShallow MergeStrategy = "shallow"
	// MergeDeep recursively merges nested maps, only replacing values at the leaf level.
	MergeDeep MergeStrategy = "deep"
)

// Options controls how the filetree is processed during marshaling.
type Options struct {
	// Include processing
	EnableIncludes bool   // Process !include, !include-text, and <<include(file)>>
	Chroot         string // Absolute path to chroot boundary (confinement boundary)
	PackDir        string // Absolute pack directory; include-cycle paths are relative to it (empty: use Chroot)

	// YAML processing
	YAMLVersion       string              // auto, 1.1, or 1.2. Empty means auto.
	collectingAnchors bool                // Internal: skip YAML 1.1 warnings while collecting anchors
	yaml11KeyWarns    map[string]struct{} // Internal: YAML 1.1 boolean keys already warned
	Mode              Mode                // Marshaling mode: canonical (default) or preserve
	MergeStrategy     MergeStrategy       // Merge strategy: shallow (default) or deep
	Anchors           string              // document, file, folder, or global. Empty means global.
	anchorRegistry    *anchorRegistry     // Internal: populated during processing when anchors are shared
	anchorPlugin      *fyamlAnchors       // Internal: Alias-Data plugin, created once per Options
	anchorHint        *anchorHintPolicy   // Internal: names the file that defines an unknown alias when anchors are off
	tagOrigins        *tagOrigins         // Internal: where custom tags were written, for warnings
	anchorDocs        map[*yaml.Node]int  // Internal: loader document index of each collected document

	// FollowExternalSymlinks packs file symlinks that resolve outside the pack
	// directory. Directory symlinks are never followed. Dangling links always error.
	// This does not change !include handling.
	FollowExternalSymlinks bool

	// JSON says the result will be written with EncodeJSON.
	JSON bool

	// NormalizeValues rewrites scalars in canonical YAML from their resolved value
	// instead of keeping them as written. JSON values are always written from the
	// resolved value. JSON keys stay as written unless NormalizeValues is set.
	NormalizeValues bool

	// YAML dump style (used by DumperOptions)
	Indent          int    // Spaces for indentation (0 or negative defaults to 2 in DumperOptions)
	IndentLists     string // "" or "off" = compact sequences (default). "on" = indent under the key
	QuotePreference string // "" or "single" = single quotes (default). "double" or "legacy"
	LineWidth       int    // 0 or negative: no wrapping. >0: wrap plain scalars at N columns

	// Logging
	Logger logger.Logger // Logger for verbose output (nil-safe: defaults to Nop())
}

// noteYAML11KeyWarn records a YAML 1.1 boolean key warning.
// It reports whether this file position and spelling have not been warned yet.
func (o *Options) noteYAML11KeyWarn(id string) bool {
	if o.yaml11KeyWarns == nil {
		o.yaml11KeyWarns = make(map[string]struct{})
	}
	if _, seen := o.yaml11KeyWarns[id]; seen {
		return false
	}
	o.yaml11KeyWarns[id] = struct{}{}
	return true
}

// log returns the logger, defaulting to Nop() if nil.
func (o *Options) log() logger.Logger {
	if o == nil || o.Logger == nil {
		return logger.Nop()
	}
	return o.Logger
}

// EffectiveIndent returns the indent value, defaulting to 2 if not set or invalid.
// Safe to call on nil receiver.
func (o *Options) EffectiveIndent() int {
	if o == nil || o.Indent < 1 {
		return 2
	}
	return o.Indent
}

// DumperOptions returns yaml.Option slice for creating a Dumper with these settings.
// Safe to call on nil receiver (returns v2 defaults: indent 2, compact sequences, single quoting, no line wrapping).
func (o *Options) DumperOptions() []yaml.Option {
	opts := []yaml.Option{yaml.WithIndent(o.EffectiveIndent())}
	// go-yaml v4's dumper wraps at 80 columns by default. v3 and v4.0.0-rc.3
	// left plain scalars on one line (emitter best_width -1). 0 and negative
	// widths mean no wrapping. The emitter treats a non-negative width of at
	// most twice the indent, including 0, as 80, so unlimited width is -1.
	// A positive LineWidth is passed through as WithLineWidth(N).
	width := -1
	if o != nil && o.LineWidth > 0 {
		width = o.LineWidth
	}
	opts = append(opts, yaml.WithLineWidth(width))

	// Compact sequences are the default. IndentLists "on" restores indented lists.
	compactSeq := o == nil || o.IndentLists != "on"
	opts = append(opts, yaml.WithCompactSeqIndent(compactSeq))

	quoteStyle := yaml.QuoteSingle
	if o != nil {
		switch o.QuotePreference {
		case "double":
			quoteStyle = yaml.QuoteDouble
		case "legacy":
			quoteStyle = yaml.QuoteLegacy
		case "single", "":
			quoteStyle = yaml.QuoteSingle
		}
	}
	opts = append(opts, yaml.WithQuotePreference(quoteStyle))

	return opts
}

// canonical reports whether canonical mode is selected. Safe to call on nil receiver.
func (o *Options) canonical() bool {
	return o == nil || o.Mode != ModePreserve
}

// normalizeValues reports whether canonical YAML rewrites scalars. Safe to call on nil receiver.
func (o *Options) normalizeValues() bool {
	return o != nil && o.NormalizeValues
}

// deepMerge reports whether nested maps are merged. Safe to call on nil receiver.
func (o *Options) deepMerge() bool {
	return o != nil && o.MergeStrategy == MergeDeep
}

// Marshal merges the tree into one node, or nil if there is no content.
// If opts is nil, processing features are disabled and canonical mode is used.
//
// In preserve mode the node keeps the authored aliases, merge keys, and comments.
// In canonical mode those are resolved; EncodeYAML then sorts the keys.
func (n *Node) Marshal(opts *Options) (*yaml.Node, error) {
	if opts != nil && opts.tagOrigins == nil {
		opts.tagOrigins = newTagOrigins()
	}

	// Phase 1: Collect anchors from all files if folder or global scope is on
	if opts != nil && opts.sharedAnchors() && opts.anchorRegistry == nil {
		registry, err := collectAnchorsFromTree(n.root(), opts)
		if err != nil {
			return nil, fmt.Errorf("failed to collect anchors: %w", err)
		}
		opts.anchorRegistry = registry
	}
	// Document scope keeps YAML's own rule and, on an unknown alias, names
	// another file that defines it. The name index itself is built only on
	// the first unknown alias, so a pack that already succeeds does not parse
	// the tree a second time.
	if opts != nil && !opts.sharedAnchors() && opts.anchorHint == nil {
		opts.anchorHint = newAnchorHint(n.root(), opts)
	}

	var (
		node *yaml.Node
		err  error
	)
	if len(n.Children) == 0 {
		node, err = n.marshalLeafNode(opts)
	} else {
		node, err = n.marshalParentNode(opts)
	}
	if err != nil {
		return nil, err
	}
	if err := checkPreserveMerges(node, opts); err != nil {
		return nil, err
	}
	return node, nil
}
