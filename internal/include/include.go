// Package include provides file inclusion pre-processing for FYAML packing.
//
// This package implements unified include processing with three mechanisms:
//   - !include tag: Include parsed YAML structures
//   - !include-text tag: Include raw text content
//   - <<include()>> directive: Backward-compatible alias for !include-text.
//     A relative path is resolved beside the including file, then from the pack root.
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

// missingIncludeError is a path that stayed inside the chroot and was not on disk.
// The text matches LoadFileText. Unwrap is the os.Root not-exist error so
// <<include()>> can fall back without matching error strings.
type missingIncludeError struct {
	path     string
	resolved string
	err      error
}

func (e *missingIncludeError) Error() string {
	return fmt.Sprintf("could not open %s for inclusion", e.path)
}

func (e *missingIncludeError) Unwrap() error { return e.err }

// readInclude reads path within chroot, resolving a relative path against baseDir.
// resolved is the absolute path opened when resolution succeeds. A missing file
// returns missingIncludeError. !include-text keeps LoadFileText's error text.
func readInclude(path, baseDir, chroot string) (text, resolved string, err error) {
	absChroot, relPath, err := resolvePath(path, baseDir, chroot)
	if err != nil {
		return "", "", err
	}
	resolved = filepath.Join(absChroot, relPath)

	// Use os.Root to read file - automatically prevents directory traversal
	root, err := os.OpenRoot(absChroot)
	if err != nil {
		return "", "", fmt.Errorf("could not open chroot %s: %w", chroot, err)
	}
	defer func() {
		_ = root.Close() // Ignore error in defer - resource cleanup
	}()

	data, err := root.ReadFile(relPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", resolved, &missingIncludeError{path: path, resolved: resolved, err: err}
		}
		return "", "", fmt.Errorf("could not open %s for inclusion", path)
	}
	return string(data), resolved, nil
}

// LoadFileText reads a file and returns its contents as a string.
// Paths are resolved relative to baseDir and must be within chroot.
func LoadFileText(path string, baseDir string, chroot string) (string, error) {
	text, _, err := readInclude(path, baseDir, chroot)
	if err == nil {
		return text, nil
	}
	var missing *missingIncludeError
	if errors.As(err, &missing) {
		return "", fmt.Errorf("could not open %s for inclusion", path)
	}
	return "", err
}

// loadDirectiveText reads one <<include()>> path.
// A relative path is resolved against baseDir first. If that file does not exist
// and packRoot is a different directory, the same relative path is resolved
// against packRoot. The file beside the including file wins when both exist.
// Absolute paths are not given a second lookup. A chroot failure on the first
// path is returned as-is, and the pack-root candidate must stay inside chroot.
// !include and !include-text do not call this.
func loadDirectiveText(path, baseDir, packRoot, chroot string, log logger.Logger) (string, error) {
	if log == nil {
		log = logger.Nop()
	}
	if filepath.IsAbs(path) || packRoot == "" || sameCleanPath(baseDir, packRoot) {
		return LoadFileText(path, baseDir, chroot)
	}

	text, _, err := readInclude(path, baseDir, chroot)
	if err == nil {
		return text, nil
	}
	var missing *missingIncludeError
	if !errors.As(err, &missing) {
		return "", err
	}

	rootText, rootResolved, rootErr := readInclude(path, packRoot, chroot)
	if rootErr == nil {
		log.Debugf("<<include(%s)>> using pack root path %s", path, rootResolved)
		return rootText, nil
	}
	var rootMissing *missingIncludeError
	if !errors.As(rootErr, &rootMissing) {
		return "", rootErr
	}
	if missing.resolved == rootMissing.resolved {
		return "", fmt.Errorf("could not open %s for inclusion", path)
	}
	return "", fmt.Errorf("could not open %s for inclusion (tried %s and %s)", path, missing.resolved, rootMissing.resolved)
}

// sameCleanPath reports whether a and b are the same directory after cleaning.
func sameCleanPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return filepath.Clean(aa) == filepath.Clean(bb)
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
	absChroot, relPath, err := resolvePath(path, baseDir, chroot)
	if err != nil {
		return nil, err
	}

	// Use os.Root to read file - automatically prevents directory traversal
	root, err := os.OpenRoot(absChroot)
	if err != nil {
		return nil, fmt.Errorf("could not open chroot %s: %w", chroot, err)
	}
	defer func() {
		_ = root.Close() // Ignore error in defer - resource cleanup
	}()

	data, err := root.ReadFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("could not open %s for inclusion: %w", path, err)
	}

	// A %YAML 1.x line go-yaml rejects is blanked and the parse is retried.
	var node *yaml.Node
	err = yamldirective.Accept(data, path, nil, func(b []byte) error {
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
	relBase  string        // pack directory: cycle paths and <<include()>> fallback are relative to it
	loadOpts []yaml.Option // plugins applied when parsing included YAML
	log      logger.Logger // verbose log for the <<include()>> pack-root fallback; nil is silent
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

		fragment, err := loadFileFragment(includePath, baseDir, chroot, chain.loadOpts)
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
// directive. A directive token inside a longer string is not a whole
// directive, and neither is more than one.
func WholeIncludeDirective(s string) bool {
	if s == "" {
		return false
	}
	matches := includeRegex.FindAllStringSubmatch(s, 2)
	return len(matches) == 1 && matches[0][0] == s
}

// ContainsIncludeDirective reports whether s contains one or more
// <<include(path)>> directives. A directive surrounded by other text counts,
// and so does more than one. MaybeIncludeFile expands each of them.
func ContainsIncludeDirective(s string) bool {
	return includeRegex.MatchString(s)
}

// MaybeIncludeFile replaces every <<include(path)>> directive in s with the
// contents of the referenced file. s is returned unchanged when it contains none.
//
// A directive may be the whole scalar or part of a larger value, and one value
// may hold several. Matches are replaced by index in a single pass, so included
// content is copied through unchanged and is never scanned for further directives.
//
// A relative path is resolved beside baseDir, then from packRoot when that
// file is missing. MaybeIncludeFile passes chroot as packRoot. The packer
// passes the directory it was asked to pack. Absolute paths and chroot checks
// are unchanged. A missing file is an error, and when both candidates are
// missing the error names both paths.
//
// This function supports the <<include(file)>> directive syntax, which was
// inspired by CircleCI's orb pack implementation.
//
// Based on CircleCI CLI v1.22.0 maybeIncludeFile:
// https://github.com/CircleCI-Public/circleci-cli/blob/v1.22.0/internal/pack/pack.go
func MaybeIncludeFile(s string, baseDir string, chroot string) (string, error) {
	return maybeIncludeFile(s, baseDir, chroot, chroot, nil)
}

func maybeIncludeFile(s, baseDir, chroot, packRoot string, log logger.Logger) (string, error) {
	// loc[0:2] spans the whole directive and loc[2:4] the captured path.
	// Replacing by index means included content cannot match a later directive.
	locs := includeRegex.FindAllStringSubmatchIndex(s, -1)
	if len(locs) == 0 {
		return s, nil
	}

	var b strings.Builder
	last := 0
	for _, loc := range locs {
		b.WriteString(s[last:loc[0]])
		content, err := loadDirectiveText(s[loc[2]:loc[3]], baseDir, packRoot, chroot, log)
		if err != nil {
			return "", err
		}
		b.WriteString(content)
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

// InlineIncludes recursively walks a yaml.Node tree, replacing <<include(file)>>
// directives in scalar node values with the contents of the referenced files.
//
// This function supports the <<include(file)>> directive syntax, which was
// inspired by CircleCI's orb pack implementation.
//
// Based on CircleCI CLI: https://github.com/CircleCI-Public/circleci-cli
func InlineIncludes(node *yaml.Node, baseDir string, chroot string) error {
	return inlineIncludes(node, baseDir, chroot, chroot, nil)
}

func inlineIncludes(node *yaml.Node, baseDir, chroot, packRoot string, log logger.Logger) error {
	if node == nil {
		return nil
	}

	// If we're dealing with a ScalarNode, we can replace the contents.
	// Otherwise, we recurse into the children of the Node.
	if node.Kind == yaml.ScalarNode && node.Value != "" {
		v, err := maybeIncludeFile(node.Value, baseDir, chroot, packRoot, log)
		if err != nil {
			return err
		}
		node.Value = v
	} else {
		for _, child := range node.Content {
			err := inlineIncludes(child, baseDir, chroot, packRoot, log)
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
// same options. Cycle detection and chroot checks are unchanged. log receives
// the verbose line when a <<include()>> path is read from the pack directory;
// nil discards it.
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
//  3. <<include()>> directives (backward-compatible alias for !include-text).
//     A relative path is resolved beside the including file, then from the pack root.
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

	// 3. Process <<include()>> directives. Relative paths fall back to the pack root.
	if err := inlineIncludes(node, baseDir, chroot, chain.relBase, chain.log); err != nil {
		return err
	}

	return nil
}
