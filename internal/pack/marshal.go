// Package filetree provides filesystem traversal for FYAML packing.
package pack

import (
	"fmt"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"go.yaml.in/yaml/v4"
)

func (n *Node) Marshal(opts *Options) (*yaml.Node, error) {
	if opts != nil && opts.TagOrigins == nil {
		opts.TagOrigins = filetree.NewTagOrigins()
	}

	// Phase 1: Collect anchors from all files if folder or global scope is on
	if opts != nil && opts.SharedAnchors() && opts.AnchorRegistry == nil {
		registry, err := collectAnchorsFromTree(n.root(), opts)
		if err != nil {
			return nil, fmt.Errorf("failed to collect anchors: %w", err)
		}
		opts.AnchorRegistry = registry
	}
	// Document scope keeps YAML's own rule and, on an unknown alias, names
	// another file that defines it. The name index itself is built only on
	// the first unknown alias, so a pack that already succeeds does not parse
	// the tree a second time.
	if opts != nil && !opts.SharedAnchors() && opts.AnchorHint == nil {
		opts.AnchorHint = newAnchorHint(n.root(), opts)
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
