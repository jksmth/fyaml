// Package filetree provides filesystem traversal for FYAML packing.
//
// This file contains code vendored and adapted from CircleCI CLI:
// https://github.com/CircleCI-Public/circleci-cli/blob/main/filetree/filetree.go
//
// Original copyright: Copyright (c) 2018 Circle Internet Services, Inc.
// Original license: MIT License
//
// Modifications:
// - Removed SpecialCase global variable
// - Added deterministic key sorting for reproducible output
// - Refactored for internal use
// - Added optional include file processing
// - Added cross-platform path normalization
// - File symlinks are confined to the pack directory; directory symlinks are not followed
package filetree

import (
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
