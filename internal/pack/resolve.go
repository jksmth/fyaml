package pack

import (
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/filetree"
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

type KeyWriter = filetree.KeyWriter
type MergeContrib = filetree.MergeContrib

func preserveOrigins(opts *Options) *filetree.TagOrigins {
	if opts == nil || opts.Canonical() {
		return nil
	}
	return opts.Origins()
}

// ensureMergeState records the keys and << already on dst before another map is merged in.
func ensureMergeState(dst *yaml.Node, opts *Options, id keyID) {
	origins := preserveOrigins(opts)
	if origins == nil || dst == nil {
		return
	}
	if origins.Ready[dst] {
		return
	}
	origins.Ready[dst] = true
	for i := 0; i+1 < len(dst.Content); i += 2 {
		key, val := dst.Content[i], dst.Content[i+1]
		if isMergeKey(key) {
			origins.Merges[dst] = append(origins.Merges[dst], filetree.MergeContrib{Key: key, Val: val, Order: origins.NodeOrder(key)})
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
	if origins.Writers[dst] == nil {
		origins.Writers[dst] = map[any]filetree.KeyWriter{}
	}
	writer := filetree.KeyWriter{Key: key, Order: origins.NodeOrder(key)}
	if origins.Ready[src] {
		if w, ok := origins.Writers[src][id(key)]; ok {
			writer = w
		}
	}
	origins.Writers[dst][keyID] = writer
}

func noteMerge(dst, key, val *yaml.Node, opts *Options) {
	origins := preserveOrigins(opts)
	if origins == nil {
		return
	}
	origins.Merges[dst] = append(origins.Merges[dst], filetree.MergeContrib{Key: key, Val: val, Order: origins.NodeOrder(key)})
}

func addPreserveMerges(dst, src, srcKey, srcVal *yaml.Node, opts *Options) {
	origins := preserveOrigins(opts)
	if origins != nil && origins.Ready[src] {
		if len(origins.Merges[src]) > 0 {
			origins.Merges[dst] = append(origins.Merges[dst], origins.Merges[src]...)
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
	dst.Content[pos+1] = &yaml.Node{Kind: yaml.SequenceNode, Tag: filetree.TagSeq, Style: yaml.FlowStyle, Content: items}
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
	if n == nil || opts == nil || opts.Canonical() {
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
	origins := opts.Origins()
	id := keyValue

	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		if isMergeKey(key) {
			continue
		}
		writer := filetree.KeyWriter{Key: key}
		if origins != nil {
			writer.Order = origins.NodeOrder(key)
			if w, ok := origins.Writers[m][id(key)]; ok {
				writer = w
			}
		}
		mergeKey, mergeVal, mergeOrder, ok := latestMergeValue(contribs, key, opts)
		if !ok || mergeOrder <= writer.Order {
			continue
		}
		same, err := preserveValuesEqual(val, mergeVal, opts)
		if err != nil || same {
			continue
		}
		return &PreserveMergeError{
			key:     key.Value,
			mergeAt: nodeAt(fileOf(origins, mergeKey), mergeKey),
			keyAt:   nodeAt(fileOf(origins, writer.Key), writer.Key),
		}
	}
	return nil
}

func mergeContribs(m *yaml.Node, opts *Options) []filetree.MergeContrib {
	origins := opts.Origins()
	if origins != nil && origins.Ready[m] {
		return origins.Merges[m]
	}
	var contribs []filetree.MergeContrib
	for i := 0; i+1 < len(m.Content); i += 2 {
		if isMergeKey(m.Content[i]) {
			contribs = append(contribs, filetree.MergeContrib{Key: m.Content[i], Val: m.Content[i+1], Order: origins.NodeOrder(m.Content[i])})
		}
	}
	return contribs
}

func latestMergeValue(contribs []filetree.MergeContrib, key *yaml.Node, opts *Options) (*yaml.Node, *yaml.Node, int, bool) {
	for i := len(contribs) - 1; i >= 0; i-- {
		resolved, err := resolveMergeMap(contribs[i].Val, opts)
		if err != nil {
			continue
		}
		if val, ok := resolvedKey(resolved, key); ok {
			return contribs[i].Key, val, contribs[i].Order, true
		}
	}
	return nil, nil, 0, false
}

func resolveMergeMap(val *yaml.Node, opts *Options) (*yaml.Node, error) {
	m := newMapping()
	mappingSet(m, &yaml.Node{Kind: yaml.ScalarNode, Tag: filetree.TagMerge, Value: "<<"}, val)
	return resolveNode(m, opts.Origins())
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
	left, err := resolveNode(explicit, opts.Origins())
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

func fileOf(origins *filetree.TagOrigins, n *yaml.Node) string {
	if origins == nil || n == nil {
		return ""
	}
	return origins.Files[n]
}

// FolderKeyError reports a key claimed by both a folder and a non-map value from a file.
// A folder always produces a map, so the two cannot share the key.
type FolderKeyError struct {
	key, at, folder string
}

func (e *FolderKeyError) Error() string {
	return fmt.Sprintf("key %q at %s is a value, but folder %s makes it a map", e.key, e.at, e.folder)
}

func newFolderKeyError(key *yaml.Node, folder string, opts *Options) error {
	name := ""
	if key != nil {
		name = key.Value
	}
	return &FolderKeyError{key: name, at: keyAt(opts, key), folder: folder}
}

func keyAt(opts *Options, n *yaml.Node) string {
	return nodeAt(fileOf(opts.Origins(), n), n)
}

// followAlias returns the node an alias points at. Other nodes are returned as-is.
func followAlias(n *yaml.Node) *yaml.Node {
	for i := 0; n != nil && n.Kind == yaml.AliasNode && i < 100; i++ {
		n = n.Alias
	}
	return n
}

func isMappingValue(n *yaml.Node) bool {
	n = followAlias(n)
	return n != nil && n.Kind == yaml.MappingNode
}

// expandAliasMapping replaces an alias-to-map with a copy of that map so a folder
// can merge into it. The anchored map itself is left unchanged.
func expandAliasMapping(n *yaml.Node) {
	resolved := followAlias(n)
	if n == nil || n.Kind != yaml.AliasNode || resolved == nil || resolved.Kind != yaml.MappingNode {
		return
	}
	clone := *resolved
	clone.Kind = yaml.MappingNode
	clone.Alias = nil
	clone.Anchor = ""
	clone.Content = append([]*yaml.Node(nil), resolved.Content...)
	*n = clone
}

func mappingLookupID(m *yaml.Node, want any, id keyID) (key, val *yaml.Node, ok bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if isMergeKey(k) {
			continue
		}
		if id(k) == want {
			return k, m.Content[i+1], true
		}
	}
	return nil, nil, false
}

func folderOf(opts *Options, m *yaml.Node, key any) string {
	origins := opts.Origins()
	if origins == nil || m == nil {
		return ""
	}
	return origins.Folders[m][key]
}

func markFolder(opts *Options, m *yaml.Node, key any, folder string) {
	origins := opts.Origins()
	if origins == nil || m == nil || folder == "" {
		return
	}
	if origins.Folders[m] == nil {
		origins.Folders[m] = map[any]string{}
	}
	origins.Folders[m][key] = folder
}

func copyFolders(opts *Options, dst, src *yaml.Node) {
	origins := opts.Origins()
	if origins == nil || dst == nil || src == nil {
		return
	}
	for key, folder := range origins.Folders[src] {
		markFolder(opts, dst, key, folder)
	}
}

func folderPath(n *Node, opts *Options) string {
	return n.packRelPath(opts) + "/"
}

// checkDirFolderClash fails when a folder would claim a key that a file already set
// to a non-map, including a non-map supplied by << in preserve mode.
func checkDirFolderClash(dst *yaml.Node, dir *Node, name string, opts *Options, id keyID) error {
	want := id(newScalarKey(name))
	folder := folderPath(dir, opts)
	if key, val, ok := mappingLookupID(dst, want, id); ok && !isMappingValue(val) {
		return newFolderKeyError(key, folder, opts)
	}
	return checkDstMergeFolderClash(dst, want, folder, opts, id)
}

// checkMergedFolderClash fails when a map merged into dst and a folder claim the
// same key and the file's value is not a map.
func checkMergedFolderClash(dst, src *yaml.Node, opts *Options, id keyID) error {
	if dst == nil || src == nil || src.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(src.Content); i += 2 {
		srcKey, srcVal := src.Content[i], src.Content[i+1]
		if isMergeKey(srcKey) {
			if err := checkSrcMergeFolderClash(dst, srcVal, opts, id); err != nil {
				return err
			}
			continue
		}
		k := id(srcKey)
		dstKey, dstVal, dstOK := mappingLookupID(dst, k, id)
		if srcFolder := folderOf(opts, src, k); srcFolder != "" && dstOK && !isMappingValue(dstVal) {
			return newFolderKeyError(dstKey, srcFolder, opts)
		}
		if dstFolder := folderOf(opts, dst, k); dstFolder != "" && !isMappingValue(srcVal) {
			return newFolderKeyError(srcKey, dstFolder, opts)
		}
		if srcFolder := folderOf(opts, src, k); srcFolder != "" {
			if err := checkDstMergeFolderClash(dst, k, srcFolder, opts, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkSrcMergeFolderClash(dst, mergeVal *yaml.Node, opts *Options, id keyID) error {
	if opts == nil || opts.Canonical() {
		return nil
	}
	resolved, err := resolveMergeMap(mergeVal, opts)
	if err != nil || resolved == nil || resolved.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(resolved.Content); i += 2 {
		k, v := resolved.Content[i], resolved.Content[i+1]
		folder := folderOf(opts, dst, id(k))
		if folder == "" || isMappingValue(v) {
			continue
		}
		return newFolderKeyError(mergeMapKey(mergeVal, k, id), folder, opts)
	}
	return nil
}

func checkDstMergeFolderClash(dst *yaml.Node, want any, folder string, opts *Options, id keyID) error {
	if opts == nil || opts.Canonical() || folder == "" {
		return nil
	}
	_, mergeVal, _, ok := mappingMerge(dst)
	if !ok {
		return nil
	}
	resolved, err := resolveMergeMap(mergeVal, opts)
	if err != nil || resolved == nil {
		return nil
	}
	for i := 0; i+1 < len(resolved.Content); i += 2 {
		k, v := resolved.Content[i], resolved.Content[i+1]
		if id(k) != want || isMappingValue(v) {
			continue
		}
		return newFolderKeyError(mergeMapKey(mergeVal, k, id), folder, opts)
	}
	return nil
}

func mergeMapKey(mergeVal, resolvedKey *yaml.Node, id keyID) *yaml.Node {
	m := followAlias(mergeVal)
	if m == nil || m.Kind != yaml.MappingNode {
		return resolvedKey
	}
	want := id(resolvedKey)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if id(m.Content[i]) == want {
			return m.Content[i]
		}
	}
	return resolvedKey
}
