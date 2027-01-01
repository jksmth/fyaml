package filetree

import (
	"fmt"

	"go.yaml.in/yaml/v4"
)

// preserve_merge.go keeps every file's << when maps are merged in preserve mode.
// Canonical mode resolves each file first, so it never sees a merge key here.

// PreserveMergeError reports a later << that would change an earlier explicit key
// if the packed YAML were read back. YAML lets the explicit key win, so preserve
// mode cannot write that output and stay equal to canonical mode.
type PreserveMergeError struct {
	key, mergeAt, keyAt string
}

func (e *PreserveMergeError) Error() string {
	return fmt.Sprintf("key %q merged by << at %s cannot override the key written at %s in preserve mode; use canonical mode", e.key, e.mergeAt, e.keyAt)
}

type keyWriter struct {
	key   *yaml.Node
	order int
}

type mergeContrib struct {
	key   *yaml.Node
	val   *yaml.Node
	order int
}

func (o *tagOrigins) nextOrder() int {
	if o == nil {
		return 0
	}
	o.seq++
	return o.seq
}

func (o *tagOrigins) stamp(n *yaml.Node, order int) {
	if o == nil || n == nil {
		return
	}
	if o.order == nil {
		o.order = map[*yaml.Node]int{}
	}
	o.order[n] = order
	for _, child := range n.Content {
		o.stamp(child, order)
	}
}

func (o *tagOrigins) nodeOrder(n *yaml.Node) int {
	if o == nil || n == nil {
		return 0
	}
	return o.order[n]
}

func preserveOrigins(opts *Options) *tagOrigins {
	if opts == nil || opts.canonical() {
		return nil
	}
	return opts.origins()
}

// ensureMergeState records the keys and << already on dst before another map is merged in.
func ensureMergeState(dst *yaml.Node, opts *Options, id keyID) {
	origins := preserveOrigins(opts)
	if origins == nil || dst == nil {
		return
	}
	if origins.ready[dst] {
		return
	}
	origins.ready[dst] = true
	for i := 0; i+1 < len(dst.Content); i += 2 {
		key, val := dst.Content[i], dst.Content[i+1]
		if isMergeKey(key) {
			origins.merges[dst] = append(origins.merges[dst], mergeContrib{key: key, val: val, order: origins.nodeOrder(key)})
			continue
		}
		noteWriter(dst, id(key), dst, key, opts, id)
	}
}

func noteWriter(dst *yaml.Node, keyID any, src, key *yaml.Node, opts *Options, id keyID) {
	origins := preserveOrigins(opts)
	if origins == nil {
		return
	}
	if origins.writers[dst] == nil {
		origins.writers[dst] = map[any]keyWriter{}
	}
	writer := keyWriter{key: key, order: origins.nodeOrder(key)}
	if origins.ready[src] {
		if w, ok := origins.writers[src][id(key)]; ok {
			writer = w
		}
	}
	origins.writers[dst][keyID] = writer
}

func noteMerge(dst, key, val *yaml.Node, opts *Options) {
	origins := preserveOrigins(opts)
	if origins == nil {
		return
	}
	origins.merges[dst] = append(origins.merges[dst], mergeContrib{key: key, val: val, order: origins.nodeOrder(key)})
}

func addPreserveMerges(dst, src, srcKey, srcVal *yaml.Node, opts *Options) {
	origins := preserveOrigins(opts)
	if origins != nil && origins.ready[src] {
		if len(origins.merges[src]) > 0 {
			origins.merges[dst] = append(origins.merges[dst], origins.merges[src]...)
		}
		return
	}
	noteMerge(dst, srcKey, srcVal, opts)
}

// combinePreserveMerge adds src's << to dst. A single << stays as written. When dst
// already has <<, both values become one sequence with the later file first, and
// a sequence value is flattened in its original order.
func combinePreserveMerge(dst, src, srcKey, srcVal *yaml.Node, opts *Options, id keyID, dstIndex map[any]int) {
	addPreserveMerges(dst, src, srcKey, srcVal, opts)

	_, dstVal, pos, exists := mappingMerge(dst)
	if !exists {
		mappingSet(dst, srcKey, srcVal)
		dstIndex[id(srcKey)] = len(dst.Content) - 2
		return
	}

	items := append([]*yaml.Node{}, mergeItems(srcVal)...)
	items = append(items, mergeItems(dstVal)...)
	dst.Content[pos+1] = &yaml.Node{Kind: yaml.SequenceNode, Tag: tagSeq, Style: yaml.FlowStyle, Content: items}
}

func mappingMerge(m *yaml.Node) (key, val *yaml.Node, pos int, ok bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil, 0, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if isMergeKey(m.Content[i]) {
			return m.Content[i], m.Content[i+1], i, true
		}
	}
	return nil, nil, 0, false
}

func mergeItems(val *yaml.Node) []*yaml.Node {
	if val != nil && val.Kind == yaml.SequenceNode {
		return val.Content
	}
	if val == nil {
		return nil
	}
	return []*yaml.Node{val}
}

// checkPreserveMerges fails when a later << would resolve differently from canonical
// mode because an earlier file wrote the same key explicitly.
func checkPreserveMerges(n *yaml.Node, opts *Options) error {
	if n == nil || opts == nil || opts.canonical() {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		if err := checkPreserveMap(n, opts); err != nil {
			return err
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if err := checkPreserveMerges(n.Content[i+1], opts); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for _, child := range n.Content {
			if err := checkPreserveMerges(child, opts); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkPreserveMap(m *yaml.Node, opts *Options) error {
	contribs := mergeContribs(m, opts)
	if len(contribs) == 0 {
		return nil
	}
	origins := opts.origins()
	id := keyValue

	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		if isMergeKey(key) {
			continue
		}
		writer := keyWriter{key: key}
		if origins != nil {
			writer.order = origins.nodeOrder(key)
			if w, ok := origins.writers[m][id(key)]; ok {
				writer = w
			}
		}
		mergeKey, mergeVal, mergeOrder, ok := latestMergeValue(contribs, key, opts)
		if !ok || mergeOrder <= writer.order {
			continue
		}
		same, err := preserveValuesEqual(val, mergeVal, opts)
		if err != nil || same {
			continue
		}
		return &PreserveMergeError{
			key:     key.Value,
			mergeAt: nodeAt(fileOf(origins, mergeKey), mergeKey),
			keyAt:   nodeAt(fileOf(origins, writer.key), writer.key),
		}
	}
	return nil
}

func mergeContribs(m *yaml.Node, opts *Options) []mergeContrib {
	origins := opts.origins()
	if origins != nil && origins.ready[m] {
		return origins.merges[m]
	}
	var contribs []mergeContrib
	for i := 0; i+1 < len(m.Content); i += 2 {
		if isMergeKey(m.Content[i]) {
			contribs = append(contribs, mergeContrib{key: m.Content[i], val: m.Content[i+1], order: origins.nodeOrder(m.Content[i])})
		}
	}
	return contribs
}

func latestMergeValue(contribs []mergeContrib, key *yaml.Node, opts *Options) (*yaml.Node, *yaml.Node, int, bool) {
	for i := len(contribs) - 1; i >= 0; i-- {
		resolved, err := resolveMergeMap(contribs[i].val, opts)
		if err != nil {
			continue
		}
		if val, ok := resolvedKey(resolved, key); ok {
			return contribs[i].key, val, contribs[i].order, true
		}
	}
	return nil, nil, 0, false
}

func resolveMergeMap(val *yaml.Node, opts *Options) (*yaml.Node, error) {
	m := newMapping()
	mappingSet(m, &yaml.Node{Kind: yaml.ScalarNode, Tag: tagMerge, Value: "<<"}, val)
	return resolveNode(m, opts.origins())
}

func resolvedKey(m *yaml.Node, key *yaml.Node) (*yaml.Node, bool) {
	if m == nil || m.Kind != yaml.MappingNode || key == nil {
		return nil, false
	}
	want := keyValue(key)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if keyValue(m.Content[i]) == want {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

func preserveValuesEqual(explicit, merged *yaml.Node, opts *Options) (bool, error) {
	left, err := resolveNode(explicit, opts.origins())
	if err != nil {
		return false, err
	}
	return resolvedEqual(left, merged), nil
}

func resolvedEqual(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case yaml.ScalarNode:
		av, aerr := scalarValue(a)
		bv, berr := scalarValue(b)
		if aerr != nil || berr != nil {
			return a.Value == b.Value && a.ShortTag() == b.ShortTag()
		}
		return av == bv
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !resolvedEqual(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := 0; i+1 < len(a.Content); i += 2 {
			other, ok := resolvedKey(b, a.Content[i])
			if !ok || !resolvedEqual(a.Content[i+1], other) {
				return false
			}
		}
		return true
	default:
		return a.Value == b.Value
	}
}

func fileOf(origins *tagOrigins, n *yaml.Node) string {
	if origins == nil || n == nil {
		return ""
	}
	return origins.files[n]
}
