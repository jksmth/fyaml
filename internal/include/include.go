// Package include provides file inclusion pre-processing for FYAML packing.
//
// This package implements unified include processing with three mechanisms:
//   - !include tag: Include parsed YAML structures
//   - !include-text tag: Include raw text content
//   - <<include()>> directive: Backward-compatible alias for !include-text
//
// The include feature is an extension to the FYAML specification and must be
// explicitly enabled via the --enable-includes flag.
//
// This file contains code adapted from:
//   - CircleCI CLI: https://github.com/CircleCI-Public/circleci-cli
//   - go-yamltools: https://github.com/jcwillox/go-yamltools
//
// Original copyright: Copyright (c) 2018 Circle Internet Services, Inc.
// Original license: MIT License
package include

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jksmth/fyaml/internal/logger"
	"github.com/jksmth/fyaml/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// includeRegex matches <<include(file)>> syntax with optional whitespace.
// View: https://regexr.com/599mq
var includeRegex = regexp.MustCompile(`<<[\s]*include\(([-\w\/\.]+)\)[\s]*>>`)

// Fragment is used to parse YAML into a node instead of an interface.
// This allows us to preserve the YAML node structure for tag processing.
type Fragment struct {
	Content *yaml.Node
}

func (f *Fragment) UnmarshalYAML(n *yaml.Node) error {
	f.Content = n
	return nil
}

// TagProcessor is a function that processes a YAML node with a specific tag.
type TagProcessor = func(n *yaml.Node, baseDir string, chroot string) error

// resolvePath resolves a path relative to baseDir and validates it's within chroot.
// Returns the absolute chroot, the relative path within chroot, and any error.
func resolvePath(path string, baseDir string, chroot string) (absChroot string, relPath string, err error) {
	// Resolve chroot to absolute path
	absChroot, err = filepath.Abs(chroot)
	if err != nil {
		return "", "", fmt.Errorf("could not resolve chroot %s: %w", chroot, err)
	}

	// Resolve the include path to absolute
	var absIncludePath string
	if filepath.IsAbs(path) {
		absIncludePath = filepath.Clean(path)
	} else {
		includePath := filepath.Join(baseDir, path)
		absIncludePath, err = filepath.Abs(includePath)
		if err != nil {
			return "", "", fmt.Errorf("could not resolve path %s for inclusion: %w", includePath, err)
		}
	}

	// Convert to relative path within chroot. filepath.Rel returns a cleaned path.
	relPath, err = filepath.Rel(absChroot, absIncludePath)
	if err != nil {
		return "", "", fmt.Errorf("could not determine relative path for %s: %w", path, err)
	}

	// ".." escapes only as a whole path element. A name that merely starts with
	// those characters ("..hidden.yml", "...yml") is still inside the chroot.
	if relPathEscapesChroot(relPath) {
		return "", "", fmt.Errorf("include path %s escapes chroot boundary %s", path, chroot)
	}

	return absChroot, relPath, nil
}

// relPathEscapesChroot reports whether a cleaned relative path leaves the chroot.
// The path escapes only when it is ".." itself or begins with ".." and a separator.
// filepath.Clean and filepath.Rel leave ".." only in those positions, so a later
// ".." element has already been collapsed before this check runs.
func relPathEscapesChroot(relPath string) bool {
	return relPath == ".." || strings.HasPrefix(relPath, ".."+string(filepath.Separator))
}

// LoadFileText reads a file and returns its contents as a string.
// Paths are resolved relative to baseDir and must be within chroot.
func LoadFileText(path string, baseDir string, chroot string) (string, error) {
	absChroot, relPath, err := resolvePath(path, baseDir, chroot)
	if err != nil {
		return "", err
	}

	// Use os.Root to read file - automatically prevents directory traversal
	root, err := os.OpenRoot(absChroot)
	if err != nil {
		return "", fmt.Errorf("could not open chroot %s: %w", chroot, err)
	}
	defer func() {
		_ = root.Close() // Ignore error in defer - resource cleanup
	}()

	data, err := root.ReadFile(relPath)
	if err != nil {
		return "", fmt.Errorf("could not open %s for inclusion", path)
	}

	return string(data), nil
}

// LoadFileFragment reads in and parses a given file returning a YAML node.
// Paths are resolved relative to baseDir and must be within chroot.
func LoadFileFragment(path string, baseDir string, chroot string) (*yaml.Node, error) {
	return loadFileFragment(path, baseDir, chroot, nil)
}

// loadFileFragment parses path as a YAML node. loadOpts, when set, are applied
// to that parse so aliases in the fragment can use the caller's anchor policy.
// Paths are resolved relative to baseDir and must be within chroot.
func loadFileFragment(path string, baseDir string, chroot string, loadOpts []yaml.Option) (*yaml.Node, error) {
	return loadFileFragmentLogged(path, baseDir, chroot, loadOpts, nil)
}

// loadFileFragmentLogged is loadFileFragment with a logger for %YAML warnings.
func loadFileFragmentLogged(path string, baseDir string, chroot string, loadOpts []yaml.Option, log logger.Logger) (*yaml.Node, error) {
	absChroot, relPath, err := resolvePath(path, baseDir, chroot)
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(absChroot)
	if err != nil {
		return nil, fmt.Errorf("could not open chroot %s: %w", chroot, err)
	}
	defer func() {
		_ = root.Close()
	}()

	data, err := root.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("could not open %s for inclusion: %w", path, err)
	}
	return decodeIncludedYAML(data, path, loadOpts, log)
}

// decodeIncludedYAML parses with yaml.Load when loadOpts is set and
// yaml.Unmarshal otherwise. A rejected %YAML directive is blanked and the
// parse is retried.
func decodeIncludedYAML(data []byte, path string, loadOpts []yaml.Option, log logger.Logger) (*yaml.Node, error) {
	var node *yaml.Node
	err := yamldirective.Accept(data, path, log, func(b []byte) error {
		if len(loadOpts) > 0 {
			var doc yaml.Node
			if err := yaml.Load(b, &doc, loadOpts...); err != nil {
				return err
			}
			node = documentContent(&doc)
			return nil
		}
		var f Fragment
		if err := yaml.Unmarshal(b, &f); err != nil {
			return err
		}
		node = f.Content
		return nil
	})
	if err != nil {
		var ver *yamldirective.VersionError
		if errors.As(err, &ver) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to parse YAML/JSON in %s: %w", path, err)
	}
	return node, nil
}

// documentContent returns the body of a parsed YAML document.
// A document with no content node is a null scalar.
func documentContent(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	}
	return doc.Content[0]
}

// HandleCustomTag recursively searches YAML nodes for the tag and calls the tag processor function.
func HandleCustomTag(n *yaml.Node, tag string, fn TagProcessor, baseDir string, chroot string) error {
	if n == nil {
		return nil
	}

	if n.Tag == tag {
		err := fn(n, baseDir, chroot)
		if err != nil {
			return err
		}
		// After processing, recursively check the replaced content for more tags
		if n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode || n.Kind == yaml.DocumentNode {
			for _, child := range n.Content {
				err := HandleCustomTag(child, tag, fn, baseDir, chroot)
				if err != nil {
					return err
				}
			}
		}
	} else {
		// Recursively search children (including DocumentNode which wraps the content)
		if n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode || n.Kind == yaml.DocumentNode {
			for _, child := range n.Content {
				err := HandleCustomTag(child, tag, fn, baseDir, chroot)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// includeChain is the set of files currently being expanded by !include,
// kept in entry order. Paths are cleaned absolute paths, so self.yml,
// ./self.yml, and sub/../self.yml compare equal. A file is entered before
// its includes are processed and left when that finishes, so a diamond or
// a repeated include is allowed and a loop is not.
type includeChain struct {
	stack    []string
	in       map[string]struct{}
	relBase  string        // directory cycle paths are shown relative to (the pack directory)
	loadOpts []yaml.Option // plugins applied when parsing included YAML
	log      logger.Logger // directive warnings for included files; nil drops them
}

func newIncludeChain(relBase string) *includeChain {
	base := relBase
	if relBase != "" {
		if abs, err := filepath.Abs(relBase); err == nil {
			base = filepath.Clean(abs)
		}
	}
	return &includeChain{
		in:      make(map[string]struct{}),
		relBase: base,
	}
}

// enter records absPath as being expanded. If it is already on the chain,
// enter returns an error that names the whole loop.
func (c *includeChain) enter(absPath string) error {
	absPath = filepath.Clean(absPath)
	if _, ok := c.in[absPath]; ok {
		return c.cycleError(absPath)
	}
	c.stack = append(c.stack, absPath)
	c.in[absPath] = struct{}{}
	return nil
}

// leave removes the file most recently entered.
func (c *includeChain) leave() {
	if len(c.stack) == 0 {
		return
	}
	last := c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
	delete(c.in, last)
}

// cycleError names the loop that reaches target (already on the chain).
// Paths are relative to the pack directory, and target is repeated to close
// the loop: include cycle detected: a.yml -> sub/b.yml -> sub/c.yml -> a.yml
func (c *includeChain) cycleError(target string) error {
	target = filepath.Clean(target)
	start := 0
	for i, p := range c.stack {
		if p == target {
			start = i
			break
		}
	}
	parts := make([]string, 0, len(c.stack)-start+1)
	for _, p := range c.stack[start:] {
		parts = append(parts, c.rel(p))
	}
	parts = append(parts, c.rel(target))
	return fmt.Errorf("include cycle detected: %s", strings.Join(parts, " -> "))
}

func (c *includeChain) rel(absPath string) string {
	if c.relBase == "" {
		return filepath.ToSlash(absPath)
	}
	rel, err := filepath.Rel(c.relBase, absPath)
	if err != nil {
		return filepath.ToSlash(absPath)
	}
	return filepath.ToSlash(rel)
}

// absoluteIncludePath resolves an include to a cleaned absolute path inside chroot.
func absoluteIncludePath(path, baseDir, chroot string) (string, error) {
	absChroot, relPath, err := resolvePath(path, baseDir, chroot)
	if err != nil {
		return "", err
	}
	return filepath.Clean(filepath.Join(absChroot, relPath)), nil
}

// ProcessIncludeTag recursively searches for the !include tag from the given node
// and replaces the tag node with content of the included file (parsed as YAML).
func ProcessIncludeTag(n *yaml.Node, baseDir string, chroot string) error {
	return processIncludeTag(n, baseDir, chroot, newIncludeChain(chroot))
}

func processIncludeTag(n *yaml.Node, baseDir string, chroot string, chain *includeChain) error {
	return HandleCustomTag(n, "!include", func(n *yaml.Node, baseDir string, chroot string) error {
		if n.Kind != yaml.ScalarNode {
			return fmt.Errorf("!include tag must be used on a scalar value, got %v", n.Kind)
		}

		// Save the include path before we replace the node
		includePath := n.Value

		absInclude, err := absoluteIncludePath(includePath, baseDir, chroot)
		if err != nil {
			return err
		}
		// A path already on the chain is a loop. Reject it before loading so a
		// file that includes itself fails on the first hop.
		if err := chain.enter(absInclude); err != nil {
			return err
		}
		defer chain.leave()

		fragment, err := loadFileFragmentLogged(includePath, baseDir, chroot, chain.loadOpts, chain.log)
		if err != nil {
			return err
		}

		// Paths inside the fragment are resolved relative to the included file,
		// not the file that included it. Process those includes before replacing
		// the node so !include, !include-text, and <<include()>> are all expanded.
		if err := processIncludes(fragment, filepath.Dir(absInclude), chroot, chain); err != nil {
			return err
		}

		// Replace the node with the (now fully processed) fragment content
		*n = *fragment
		return nil
	}, baseDir, chroot)
}

// ProcessIncludeTextTag recursively searches for the !include-text tag from the given node
// and replaces the tag node with the raw text content of the included file.
func ProcessIncludeTextTag(n *yaml.Node, baseDir string, chroot string) error {
	return HandleCustomTag(n, "!include-text", func(n *yaml.Node, baseDir string, chroot string) error {
		if n.Kind != yaml.ScalarNode {
			return fmt.Errorf("!include-text tag must be used on a scalar value, got %v", n.Kind)
		}

		text, err := LoadFileText(n.Value, baseDir, chroot)
		if err != nil {
			return err
		}

		// Replace node with text content
		// Clear Tag to remove the custom !include-text tag from output
		n.Tag = ""
		n.Value = text
		return nil
	}, baseDir, chroot)
}

// WholeIncludeDirective reports whether s is exactly one <<include(path)>>
// directive, the form InlineIncludes replaces. A directive token inside a
// longer string is not a whole directive, and neither is more than one.
func WholeIncludeDirective(s string) bool {
	if s == "" {
		return false
	}
	matches := includeRegex.FindAllStringSubmatch(s, 2)
	return len(matches) == 1 && matches[0][0] == s
}

// MaybeIncludeFile checks if the string s is an include directive and returns
// the file contents if so. Returns the original string if not an include.
//
// The entire string must be an include statement - partial includes are not allowed.
// Only one include per value is permitted.
//
// This function supports the <<include(file)>> directive syntax, which was
// inspired by CircleCI's orb pack implementation.
//
// Based on CircleCI CLI: https://github.com/CircleCI-Public/circleci-cli
func MaybeIncludeFile(s string, baseDir string, chroot string) (string, error) {
	// Only find up to 2 matches, because we throw an error if we find >1
	includeMatches := includeRegex.FindAllStringSubmatch(s, 2)
	if len(includeMatches) > 1 {
		return "", fmt.Errorf("multiple include statements: '%s'", s)
	}

	if len(includeMatches) == 1 {
		match := includeMatches[0]
		fullMatch, subMatch := match[0], match[1]

		// Throw an error if the entire string wasn't matched
		if fullMatch != s {
			return "", fmt.Errorf("entire string must be include statement: '%s'", s)
		}

		// Use shared LoadFileText for actual file loading
		return LoadFileText(subMatch, baseDir, chroot)
	}

	return s, nil
}

// InlineIncludes recursively walks a yaml.Node tree, replacing <<include(file)>>
// directives in scalar node values with the contents of the referenced files.
//
// This function supports the <<include(file)>> directive syntax, which was
// inspired by CircleCI's orb pack implementation.
//
// Based on CircleCI CLI: https://github.com/CircleCI-Public/circleci-cli
func InlineIncludes(node *yaml.Node, baseDir string, chroot string) error {
	if node == nil {
		return nil
	}

	// If we're dealing with a ScalarNode, we can replace the contents.
	// Otherwise, we recurse into the children of the Node.
	if node.Kind == yaml.ScalarNode && node.Value != "" {
		v, err := MaybeIncludeFile(node.Value, baseDir, chroot)
		if err != nil {
			return err
		}
		node.Value = v
	} else {
		for _, child := range node.Content {
			err := InlineIncludes(child, baseDir, chroot)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// ProcessIncludesInFile processes includes in node, which was loaded from filePath.
// filePath is pushed onto the include chain for the call so a file that includes
// itself is reported as a cycle on the first hop. relBase is the directory cycle
// paths are shown relative to (the pack directory). An empty relBase uses chroot.
func ProcessIncludesInFile(node *yaml.Node, filePath, baseDir, chroot, relBase string) error {
	return ProcessIncludesInFileWithOptions(node, filePath, baseDir, chroot, relBase, nil)
}

// ProcessIncludesInFileWithOptions is ProcessIncludesInFile with loader options
// applied when parsing included YAML. Pass yaml.WithPlugin so aliases in those
// fragments resolve against the caller's anchor policy. Nested includes use the
// same options. log receives %YAML directive warnings for included files; nil
// drops them. Cycle detection and chroot checks are unchanged.
func ProcessIncludesInFileWithOptions(node *yaml.Node, filePath, baseDir, chroot, relBase string, log logger.Logger, loadOpts ...yaml.Option) error {
	if relBase == "" {
		relBase = chroot
	}
	chain := newIncludeChain(relBase)
	chain.loadOpts = loadOpts
	chain.log = log
	if filePath != "" {
		absFile, err := filepath.Abs(filePath)
		if err != nil {
			return fmt.Errorf("could not resolve %s: %w", filePath, err)
		}
		if err := chain.enter(absFile); err != nil {
			return err
		}
		defer chain.leave()
	}
	return processIncludes(node, baseDir, chroot, chain)
}

// ProcessIncludes is the main entry point for all include processing.
// It processes includes in the correct order:
//  1. !include tags (YAML structures)
//  2. !include-text tags (text content)
//  3. <<include()>> directives (backward-compatible alias for !include-text)
//
// Cyclic !include references are reported as an error. Callers that know which
// file is being expanded should use ProcessIncludesInFile so a self-include is
// caught on the first hop.
func ProcessIncludes(node *yaml.Node, baseDir string, chroot string) error {
	return processIncludes(node, baseDir, chroot, newIncludeChain(chroot))
}

func processIncludes(node *yaml.Node, baseDir, chroot string, chain *includeChain) error {
	if node == nil {
		return nil
	}

	// 1. Process !include tags (YAML structures)
	if err := processIncludeTag(node, baseDir, chroot, chain); err != nil {
		return err
	}

	// 2. Process !include-text tags (text content)
	if err := ProcessIncludeTextTag(node, baseDir, chroot); err != nil {
		return err
	}

	// 3. Process <<include()>> directives (backward compat)
	if err := InlineIncludes(node, baseDir, chroot); err != nil {
		return err
	}

	return nil
}
