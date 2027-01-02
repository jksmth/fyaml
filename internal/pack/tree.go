package pack

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Node represents a node in the filetree
type Node struct {
	FullPath string
	Info     os.FileInfo
	Children []*Node
	Parent   *Node
}

// PathNodes is a map of filepaths to tree nodes with ordered path keys.
type PathNodes struct {
	Map  map[string]*Node
	Keys []string
}

// NewTree creates a new filetree starting at the root.
// It collects all YAML files and directories, skipping dotfiles and dotfolders.
func NewTree(rootPath string) (*Node, error) {
	absRootPath, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}

	pathNodes, err := collectNodes(absRootPath)
	if err != nil {
		return nil, err
	}

	// Sort keys for deterministic ordering
	sort.Strings(pathNodes.Keys)

	rootNode := buildTree(absRootPath, pathNodes)

	return rootNode, err
}

// collectNodes walks absRootPath and returns nodes keyed by a canonical path.
// Canonical key = normalized absolute path (forward slashes for cross-platform consistency).
func collectNodes(absRootPath string) (PathNodes, error) {
	pathNodes := PathNodes{
		Map:  make(map[string]*Node),
		Keys: []string{},
	}

	err := filepath.Walk(absRootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip dotfolders (but not the root itself).
		// filepath.Walk does not follow directory symlinks.
		if absRootPath != path && dotfolder(info) {
			return filepath.SkipDir
		}

		// Leave directory symlinks out of the tree (still not followed) and
		// skip sockets, FIFOs, and devices instead of reading them. The root
		// itself is always recorded.
		if path != absRootPath && skipUnpackedEntry(path, info) {
			return nil
		}

		fp, err := filepath.Abs(path)
		if err != nil {
			return err
		}

		key := filepath.ToSlash(fp) // canonical key for cross-platform determinism

		pathNodes.Keys = append(pathNodes.Keys, key)
		pathNodes.Map[key] = &Node{
			FullPath: fp, // keep native absolute path for I/O
			Info:     info,
			Children: make([]*Node, 0),
		}

		return nil
	})

	return pathNodes, err
}

func buildTree(absRootPath string, pathNodes PathNodes) *Node {
	var rootNode *Node

	rootKey := filepath.ToSlash(absRootPath) // canonical root key

	for _, key := range pathNodes.Keys {
		node := pathNodes.Map[key]

		// Dotfile and extension filters apply to regular files and to file
		// symlinks, using the link's own name. The root node is always kept.
		if rootKey != key && !node.Info.IsDir() {
			if dotfile(node.Info) || !isYaml(node.Info) {
				continue
			}
		}

		parentKey := filepath.ToSlash(filepath.Dir(node.FullPath))
		if parent, exists := pathNodes.Map[parentKey]; exists {
			node.Parent = parent
			parent.Children = append(parent.Children, node)
		} else {
			// Only true for the actual root directory node
			rootNode = node
		}
	}

	if rootNode != nil {
		sortChildren(rootNode)
	}

	return rootNode
}

// PathLess reports whether pack walks path a before path b.
// Pack sorts children by canonical path with forward slashes.
func PathLess(a, b string) bool {
	return filepath.ToSlash(a) < filepath.ToSlash(b)
}

func sortChildren(node *Node) {
	// Deterministic across OS: compare canonical absolute paths
	sort.Slice(node.Children, func(i, j int) bool {
		return PathLess(node.Children[i].FullPath, node.Children[j].FullPath)
	})
	for _, child := range node.Children {
		sortChildren(child)
	}
}

// collectFileNodes recursively collects all file nodes (non-directories) from the tree.
// Since buildTree already filters out non-YAML files, this returns all YAML/JSON files.
func collectFileNodes(node *Node) []*Node {
	var files []*Node
	if !node.Info.IsDir() {
		files = append(files, node)
	}
	for _, child := range node.Children {
		files = append(files, collectFileNodes(child)...)
	}
	return files
}

// --- Node helper methods ---

func (n *Node) basename() string {
	return n.Info.Name()
}

func (n *Node) name() string {
	// Directory names are keys as written. Only files drop their extension.
	if n.Info.IsDir() {
		return n.basename()
	}
	return KeyFromFileName(n.basename())
}

func (n *Node) root() *Node {
	root := n.Parent
	if root == nil {
		return n
	}
	for root.Parent != nil {
		root = root.Parent
	}
	return root
}

func (n *Node) rootFile() bool {
	return n.Info.Mode().IsRegular() && n.root() == n.Parent
}

func (n *Node) specialCase() bool {
	return IsParentFileName(n.basename())
}

func (n *Node) specialCaseDirectory() bool {
	return n.Info.IsDir() && strings.HasPrefix(n.basename(), "@")
}

// --- File detection helpers ---

func dotfile(info os.FileInfo) bool {
	return IsDotName(info.Name())
}

func dotfolder(info os.FileInfo) bool {
	return info.IsDir() && dotfile(info)
}

// isYaml checks if a file is a supported YAML/JSON file.
// Note: This project is YAML-first; JSON support is provided as a convenience
// since JSON is a subset of YAML.
func isYaml(info os.FileInfo) bool {
	return IsYAMLFileName(info.Name())
}

var (
	yamlFileName   = regexp.MustCompile(`.+\.(yml|yaml|json)$`)
	dotName        = regexp.MustCompile(`^\..+`)
	parentFileName = regexp.MustCompile(`^@.*\.(yml|yaml|json)$`)
)

// IsYAMLFileName reports whether pack loads name as a YAML or JSON file.
// The match is case-sensitive, the same rule pack uses when it walks a folder.
func IsYAMLFileName(name string) bool {
	return yamlFileName.MatchString(name)
}

// IsDotName reports whether pack skips name as a dotfile.
func IsDotName(name string) bool {
	return dotName.MatchString(name)
}

// IsParentFileName reports whether pack treats name as a parent @ file.
func IsParentFileName(name string) bool {
	return parentFileName.MatchString(name)
}

// ParentFileName returns the parent @ file pack reads for extension ext.
func ParentFileName(ext string) string {
	return "@" + ext
}

// KeyFromFileName returns the map key pack derives from a file name.
func KeyFromFileName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// symlinkHopLimit is the maximum number of links followed in one chain.
// Tests lower it to cover the limit without building a long chain.
var symlinkHopLimit = 255

// readlinkFn is os.Readlink. Tests replace it to cover a failed readlink.
var readlinkFn = os.Readlink

var (
	errSymlinkCycle = errors.New("symlink cycle")
	errSymlinkHops  = errors.New("too many levels of symbolic links")
)

// skipUnpackedEntry reports whether a walked entry should be left out of the tree.
// Directory symlinks are not followed. Sockets, FIFOs, and device files are
// skipped rather than opened. Dangling and cyclic symlinks are kept so the
// read can fail with an error that names the link; buildTree still applies
// the dotfile and extension filters to the link's own name.
func skipUnpackedEntry(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(path)
		if err != nil {
			// Dangling or cyclic. Name filters and the read path decide.
			return false
		}
		if target.IsDir() || !target.Mode().IsRegular() {
			return true
		}
		return false
	}
	if info.IsDir() || info.Mode().IsRegular() {
		return false
	}
	return true
}

func (n *Node) packDirectory(opts *Options) string {
	if opts != nil && opts.PackDir != "" {
		return opts.PackDir
	}
	return n.root().FullPath
}

// packRelPath is the link path relative to the pack directory, using slashes.
func (n *Node) packRelPath(opts *Options) string {
	rel, err := filepath.Rel(n.packDirectory(opts), n.FullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return n.Info.Name()
	}
	return filepath.ToSlash(rel)
}

// readPackFile reads a tree file. With FollowExternalSymlinks false, the
// bytes come from os.Root opened on the pack directory. File symlinks whose
// resolved target is outside that directory fail unless the flag is set.
// Non-regular files are skipped.
func (n *Node) readPackFile(opts *Options) ([]byte, error) {
	info, err := os.Lstat(n.FullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return n.readSymlink(opts)
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	if opts != nil && opts.FollowExternalSymlinks {
		data, readErr := os.ReadFile(n.FullPath)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, readErr)
		}
		return normalizeNewlines(data), nil
	}
	rel, err := filepath.Rel(n.packDirectory(opts), n.FullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("failed to read file %s: path escapes the pack directory", n.FullPath)
	}
	return readWithinPack(n.packDirectory(opts), rel, n.FullPath)
}

func (n *Node) readSymlink(opts *Options) ([]byte, error) {
	follow := opts != nil && opts.FollowExternalSymlinks
	link := n.packRelPath(opts)

	resolved, missing, info, err := resolveSymlinkChain(n.FullPath)
	if missing != "" {
		return nil, fmt.Errorf("symlink %s is broken: target %s does not exist", link, missing)
	}
	if err != nil {
		return nil, fmt.Errorf("symlink %s is broken: %w", link, err)
	}
	// Sockets, FIFOs, devices, and directories are skipped. This includes a
	// link whose final target is outside the pack directory.
	if info == nil || !info.Mode().IsRegular() {
		return nil, nil
	}

	packRoot := n.packDirectory(opts)
	realRoot, realTarget, err := realPaths(packRoot, resolved)
	if err != nil {
		return nil, fmt.Errorf("symlink %s: %w", link, err)
	}
	rel, inside := relativeInside(realRoot, realTarget)
	if !inside && !follow {
		return nil, fmt.Errorf("symlink %s points outside the pack directory (%s); use --follow-external-symlinks to allow", link, realTarget)
	}
	if follow {
		// #nosec G304 -- opted in with FollowExternalSymlinks; target may be outside the pack directory
		data, readErr := os.ReadFile(realTarget)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", n.FullPath, readErr)
		}
		return normalizeNewlines(data), nil
	}

	// os.Root rejects absolute symlink targets even when they land inside the
	// root, and it stops after a short chain. The walk above decides inside
	// versus outside and names the link. Reading the resolved path through
	// os.Root still confines the open to the pack directory, including when
	// the file is replaced by an escaping symlink before the read.
	return readWithinPack(packRoot, rel, n.FullPath)
}

// resolveSymlinkChain follows path through symbolic links.
// resolved is the cleaned absolute path of the final non-symlink.
// missing is set when a link target does not exist.
// info describes that final file when resolution succeeds.
func resolveSymlinkChain(path string) (resolved, missing string, info os.FileInfo, err error) {
	cur := filepath.Clean(path)
	seen := make(map[string]struct{}, 4)
	for hop := 0; hop < symlinkHopLimit; hop++ {
		if _, ok := seen[cur]; ok {
			return "", "", nil, errSymlinkCycle
		}
		seen[cur] = struct{}{}

		st, lerr := os.Lstat(cur)
		if lerr != nil {
			if os.IsNotExist(lerr) {
				return "", cur, nil, nil
			}
			return "", "", nil, lerr
		}
		if st.Mode()&os.ModeSymlink == 0 {
			return cur, "", st, nil
		}
		target, rerr := readlinkFn(cur)
		if rerr != nil {
			return "", "", nil, rerr
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cur), target)
		}
		cur = filepath.Clean(target)
	}
	return "", "", nil, errSymlinkHops
}

// realPaths resolves parent symlinks on the pack root and the target so a
// pack path under a symlinked directory (macOS /tmp -> /private/tmp) compares
// equal to a target that uses the other spelling.
func realPaths(packRoot, target string) (realRoot, realTarget string, err error) {
	realRoot, err = filepath.EvalSymlinks(packRoot)
	if err != nil {
		return "", "", fmt.Errorf("resolve pack directory: %w", err)
	}
	realTarget, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", "", fmt.Errorf("resolve symlink target: %w", err)
	}
	return realRoot, realTarget, nil
}

// relativeInside reports whether target is lexically inside root.
// Both paths should already be symlink-resolved.
func relativeInside(root, target string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// readWithinPack reads rel through os.Root opened on packRoot.
// rel is relative to the real pack directory and must stay inside it.
func readWithinPack(packRoot, rel, display string) ([]byte, error) {
	root, err := os.OpenRoot(packRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to open pack directory %s: %w", packRoot, err)
	}
	defer func() {
		_ = root.Close()
	}()
	data, err := root.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", display, err)
	}
	return normalizeNewlines(data), nil
}

// normalizeNewlines turns CR and CRLF into LF so a Windows YAML file parses
// the same way as the same file with Unix line endings.
func normalizeNewlines(data []byte) []byte {
	if !bytes.Contains(data, []byte{'\r'}) {
		return data
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(data, []byte{'\r'}, []byte{'\n'})
}

// warnSameNameFiles logs one warning for each group of files in n that differ only
// by extension. Those files map to the same key, or merge into the same parent
// map, and later files win. Merge behavior is unchanged.
func warnSameNameFiles(n *Node, opts *Options) {
	if n == nil {
		return
	}
	order := []string{}
	groups := map[string][]*Node{}
	for _, child := range n.Children {
		if child.Info.IsDir() || !isYaml(child.Info) {
			continue
		}
		key := child.name()
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], child)
	}
	for _, key := range order {
		files := groups[key]
		if len(files) < 2 {
			continue
		}
		paths := make([]string, len(files))
		for i, file := range files {
			paths[i] = file.packRelPath(opts)
		}
		list := joinAnd(paths)
		quant := "all"
		if len(files) == 2 {
			quant = "both"
		}
		if files[0].rootFile() || files[0].specialCase() {
			opts.Log().Warnf("%s %s merge into the parent map; they are merged in that order, later files win", list, quant)
			continue
		}
		opts.Log().Warnf("%s %s set key %q; they are merged in that order, later files win", list, quant, key)
	}
}

// joinAnd lists names as "a and b" or "a, b and c".
func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}
