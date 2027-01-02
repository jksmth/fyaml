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

// marshal_node.go builds the yaml.Node tree for files and directories, and contains
// yaml.Node utility functions.

// isEmptyNode checks if a yaml.Node is nil or an empty mapping.
func isEmptyNode(node *yaml.Node) bool {
	if node == nil {
		return true
	}
	if node.Kind == yaml.MappingNode {
		return len(node.Content) == 0
	}
	return false
}

// newMapping creates an empty yaml.Node of kind MappingNode.
func newMapping() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

// keyID returns a comparable value that identifies a mapping key when mappings are
// merged. Two keys with the same ID are the same key.
type keyID func(key *yaml.Node) any

// keyText identifies a key by its text alone, so 1 and "1" are the same key.
func keyText(key *yaml.Node) any { return key.Value }

// keyValue identifies a key by type and value, so 1 and "1" are different keys and
// 1 and 0x1 are the same key. A custom tag does not count: !x a and a are the same
// key. An unreadable scalar falls back to its text.
func keyValue(key *yaml.Node) any {
	if key != nil && key.Kind == yaml.AliasNode && key.Alias != nil {
		return keyValue(key.Alias)
	}
	value, err := scalarValue(key)
	if err != nil {
		return key.Value
	}
	return value
}

// mappingGet finds a string key in a mapping node and returns its value node.
func mappingGet(m *yaml.Node, key string, id keyID) (val *yaml.Node, ok bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Kind == yaml.ScalarNode && id(k) == any(key) {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

// mappingSet adds a key-value pair to a mapping node.
func mappingSet(m *yaml.Node, keyNode, valNode *yaml.Node) {
	m.Content = append(m.Content, keyNode, valNode)
}

// newScalarKey creates a scalar key node from a string.
func newScalarKey(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

// DerivedKey returns the key node pack writes for a file or folder name.
// The name cannot carry quoting, so pack quotes spellings a YAML reader would
// otherwise change.
func DerivedKey(name string, opts *Options) *yaml.Node {
	key := newScalarKey(name)
	key.Style = stringStyle(name, opts)
	return key
}

// mergeMapping merges src mapping node into dst mapping node.
// Later (src) values overwrite earlier (dst) values - "later wins" semantics.
// A custom tag on a key or a mapping is overwritten only by another custom tag.
func mergeMapping(dst, src *yaml.Node, opts *Options, id keyID) {
	if src == nil || dst == nil {
		return
	}
	if dst.Kind != yaml.MappingNode || src.Kind != yaml.MappingNode {
		return
	}

	mergeTag(dst, src, opts)

	preserve := opts != nil && !opts.Canonical()
	if preserve {
		ensureMergeState(dst, opts, id)
	}

	// Build index of dst keys -> key node position
	dstIndex := make(map[any]int, len(dst.Content)/2)
	for i := 0; i+1 < len(dst.Content); i += 2 {
		dstIndex[id(dst.Content[i])] = i
	}

	// Walk src in authored order
	for i := 0; i+1 < len(src.Content); i += 2 {
		srcKey := src.Content[i]
		srcVal := src.Content[i+1]
		k := id(srcKey)

		if preserve && isMergeKey(srcKey) {
			combinePreserveMerge(dst, src, srcKey, srcVal, opts, id, dstIndex)
			continue
		}

		dstKeyPos, exists := dstIndex[k]
		if !exists {
			// New key - add it
			mappingSet(dst, srcKey, srcVal)
			dstIndex[k] = len(dst.Content) - 2
			if preserve {
				noteWriter(dst, k, src, srcKey, opts, id)
			}
			continue
		}

		if customTag(srcKey) != "" {
			warnReplacedTag(dst.Content[dstKeyPos], srcKey, opts)
			dst.Content[dstKeyPos] = srcKey
		}

		// Existing key - deep merge if both are maps, otherwise replace
		if opts.DeepMerge() {
			dstVal := dst.Content[dstKeyPos+1]
			if dstVal.Kind == yaml.MappingNode && srcVal.Kind == yaml.MappingNode {
				mergeMapping(dstVal, srcVal, opts, id)
				continue
			}
		}
		dst.Content[dstKeyPos+1] = srcVal
		if preserve {
			noteWriter(dst, k, src, srcKey, opts, id)
		}
	}
}

// marshalLeafNode returns the content of a file. Canonical mode resolves each
// document in parseYAMLFile, before the documents are merged.
func (n *Node) marshalLeafNode(opts *Options) (*yaml.Node, error) {
	return n.parseYAMLFile(opts)
}

// marshalParentNode returns the merged content of a directory.
func (n *Node) marshalParentNode(opts *Options) (*yaml.Node, error) {
	subtree := newMapping()

	// Preserve and canonical compare keys by type and value, so 1 and "1" stay
	// separate while 1 and 0x1 are the same key.
	id := keyValue

	warnSameNameFiles(n, opts)

	for _, child := range n.Children {
		// Use child.Marshal() to ensure anchor registry is available and processing is consistent
		c, err := child.Marshal(opts)
		if err != nil {
			return nil, err
		}

		if isEmptyNode(c) {
			continue
		}
		if c.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("expected a map, got a `%v` which is not supported at this time for \"%s\"", c.Kind, child.FullPath)
		}

		if child.rootFile() || child.specialCaseDirectory() || child.specialCase() {
			if err := checkMergedFolderClash(subtree, c, opts, id); err != nil {
				return nil, err
			}
			mergeMapping(subtree, c, opts, id)
			copyFolders(opts, subtree, c)
			continue
		}

		childName := child.name()
		if child.Info.IsDir() {
			if err := checkDirFolderClash(subtree, child, childName, opts, id); err != nil {
				return nil, err
			}
		}
		dv, ok := mappingGet(subtree, childName, id)
		if !ok {
			dv = newMapping()
			// A file or directory name cannot be quoted by its author, so no.yml
			// would become a plain no, which YAML 1.1 parsers read as false.
			// Canonical and preserve mode both quote these derived keys.
			mappingSet(subtree, DerivedKey(childName, opts), dv)
		} else if child.Info.IsDir() && isMappingValue(dv) {
			expandAliasMapping(dv)
		} else if opts.Canonical() && dv.Kind != yaml.MappingNode {
			// The file replaces a scalar or list that an earlier file set under
			// its name. Preserve mode keeps the earlier value.
			*dv = *newMapping()
		}
		mergeMapping(dv, c, opts, id)
		if child.Info.IsDir() {
			markFolder(opts, subtree, id(newScalarKey(childName)), folderPath(child, opts))
		}
	}

	if len(subtree.Content) == 0 {
		return nil, nil
	}

	return subtree, nil
}
