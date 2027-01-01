package filetree

import (
	"fmt"

	"go.yaml.in/yaml/v4"
)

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
	return nodeAt(fileOf(opts.origins(), n), n)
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
	origins := opts.origins()
	if origins == nil || m == nil {
		return ""
	}
	return origins.folders[m][key]
}

func markFolder(opts *Options, m *yaml.Node, key any, folder string) {
	origins := opts.origins()
	if origins == nil || m == nil || folder == "" {
		return
	}
	if origins.folders[m] == nil {
		origins.folders[m] = map[any]string{}
	}
	origins.folders[m][key] = folder
}

func copyFolders(opts *Options, dst, src *yaml.Node) {
	origins := opts.origins()
	if origins == nil || dst == nil || src == nil {
		return
	}
	for key, folder := range origins.folders[src] {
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
	if opts == nil || opts.canonical() {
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
	if opts == nil || opts.canonical() || folder == "" {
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
