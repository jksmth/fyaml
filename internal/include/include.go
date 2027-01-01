// Package include provides file inclusion pre-processing for FYAML packing.
//
// This package implements unified include processing with three mechanisms:
//   - !include tag: Include parsed YAML structures
//   - !include-text tag: Include raw text content
//   - <<include()>> directive: Backward-compatible alias for !include-text
//
// The include feature is an extension to the FYAML specification. It is on by
// default and can be turned off with --includes=false.
//
// This file contains code adapted from:
//   - CircleCI CLI: https://github.com/CircleCI-Public/circleci-cli
//   - go-yamltools: https://github.com/jcwillox/go-yamltools
//
// Original copyright: Copyright (c) 2018 Circle Internet Services, Inc.
// Original license: MIT License
package include

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jksmth/fyaml/v2/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// Error is an include that could not be completed. Path is the include path
// as written. Loc is the tree-relative file:line:col of the include when known.
type Error struct {
	Path   string
	Loc    string
	Reason string
}

func (e *Error) Error() string {
	if e.Loc != "" {
		return fmt.Sprintf("cannot include %q at %s: %s", e.Path, e.Loc, e.Reason)
	}
	return fmt.Sprintf("cannot include %q: %s", e.Path, e.Reason)
}

func includeErrorf(path, reason string) error {
	return &Error{Path: path, Reason: reason}
}

func nodeLoc(file string, n *yaml.Node) string {
	if file == "" {
		return ""
	}
	if n != nil && n.Line > 0 {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return file
}

func (c *includeChain) currentRel() string {
	if c == nil || len(c.stack) == 0 {
		return ""
	}
	return c.rel(c.stack[len(c.stack)-1])
}

// locate adds the include site to err when err is an *Error without a location.
func (c *includeChain) locate(n *yaml.Node, err error) error {
	var e *Error
	if err == nil || !errors.As(err, &e) || e.Loc != "" {
		return err
	}
	loc := nodeLoc(c.currentRel(), n)
	if loc == "" {
		return err
	}
	cp := *e
	cp.Loc = loc
	return &cp
}

// includeRegex matches <<include(file)>> syntax with optional whitespace.
// The path may use / or \, so a Windows relative path is recognized.
// View: https://regexr.com/599mq
var includeRegex = regexp.MustCompile(`<<[\s]*include\(([-\w\/\\\.]+)\)[\s]*>>`)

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

// resolvePath resolves an include path and validates it's within chroot.
// A path with a leading / is resolved from the chroot root. Any other path
// is resolved relative to baseDir. Real absolute filesystem paths are not used.
// Returns the absolute chroot, the relative path within chroot, and any error.
func resolvePath(path string, baseDir string, chroot string) (absChroot string, relPath string, err error) {
	// Resolve chroot to absolute path
	absChroot, err = filepath.Abs(chroot)
	if err != nil {
		return "", "", fmt.Errorf("could not resolve chroot %s: %w", chroot, err)
	}

	// Resolve the include path to absolute
	var includePath string
	if strings.HasPrefix(path, "/") {
		// Strip the leading slash so filepath.Join keeps absChroot. Join drops
		// earlier elements when a later one is itself absolute.
		includePath = filepath.Join(absChroot, filepath.FromSlash(strings.TrimLeft(path, "/")))
	} else {
		includePath = filepath.Join(baseDir, path)
	}
	absIncludePath, err := filepath.Abs(includePath)
	if err != nil {
		return "", "", fmt.Errorf("could not resolve path %s for inclusion: %w", includePath, err)
	}

	// Convert to relative path within chroot. filepath.Rel returns a cleaned path.
	relPath, err = filepath.Rel(absChroot, absIncludePath)
	if err != nil {
		return "", "", fmt.Errorf("could not determine relative path for %s: %w", path, err)
	}

	// ".." escapes only as a whole path element. A name that merely starts with
	// those characters ("..hidden.yml", "...yml") is still inside the chroot.
	if relPathEscapesChroot(relPath) {
		return "", "", includeErrorf(path, fmt.Sprintf("path is outside the chroot %s", absChroot))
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
// A path with a leading / is resolved from the chroot root. Any other path
// is resolved relative to baseDir. The result must stay within chroot.
func LoadFileText(path string, baseDir string, chroot string) (string, error) {
	data, err := readIncludeFile(path, baseDir, chroot)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// readIncludeFile resolves path and reads it from inside chroot.
func readIncludeFile(path, baseDir, chroot string) ([]byte, error) {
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
		return nil, includeErrorf(path, includeReadReason(root, relPath, err))
	}
	if bytes.Contains(data, []byte{'\r'}) {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		data = bytes.ReplaceAll(data, []byte{'\r'}, []byte{'\n'})
	}
	return data, nil
}

// includeReadReason turns a chroot read failure into a short reason.
// The raw openat text is left out.
func includeReadReason(root *os.Root, relPath string, err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "file not found"
	}
	if info, statErr := root.Stat(relPath); statErr == nil && info.IsDir() {
		return "is a directory"
	}
	if errors.Is(err, fs.ErrPermission) {
		return "permission denied"
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) && pathErr.Err != nil {
		return pathErr.Err.Error()
	}
	return "could not read file"
}

// LoadFileFragment reads in and parses a given file returning a YAML node.
// A path with a leading / is resolved from the chroot root. Any other path
// is resolved relative to baseDir. The result must stay within chroot.
func LoadFileFragment(path string, baseDir string, chroot string) (*yaml.Node, error) {
	node, _, err := loadFileFragment(path, baseDir, chroot, nil)
	return node, err
}

// loadFileFragment parses path as a YAML node. loadOpts, when set, are applied
// to that parse so aliases in the fragment can use the caller's anchor policy.
// A path with a leading / is resolved from the chroot root. Any other path
// is resolved relative to baseDir. The result must stay within chroot.
// The returned bytes are the file contents that were parsed.
func loadFileFragment(path string, baseDir string, chroot string, loadOpts []yaml.Option) (*yaml.Node, []byte, error) {
	data, err := readIncludeFile(path, baseDir, chroot)
	if err != nil {
		return nil, nil, err
	}

	// A %YAML 1.x line go-yaml rejects is blanked and the parse is retried.
	var node *yaml.Node
	err = yamldirective.Accept(data, path, nil, func(b []byte) error {
		if len(loadOpts) > 0 {
			var doc yaml.Node
			if err := yaml.Load(b, &doc, loadOpts...); err != nil {
				// An empty, whitespace-only, or comment-only stream has no
				// document. Packing skips those files; as an included value
				// the same stream is a null scalar.
				if noDocumentsInStream(err) {
					node = documentContent(nil)
					return nil
				}
				return err
			}
			node = documentContent(&doc)
			return nil
		}
		var f Fragment
		if err := yaml.Unmarshal(b, &f); err != nil {
			return err
		}
		// yaml.Unmarshal does not call UnmarshalYAML for a null document, so
		// Fragment.Content stays nil for an empty stream and for explicit null.
		node = fragmentNode(f.Content)
		return nil
	})
	if err != nil {
		if msg, ok := includeAmbiguousAnchor(err, path); ok {
			return nil, nil, includeErrorf(path, msg)
		}
		if msg, ok := includeUnknownAnchor(err, path); ok {
			return nil, nil, includeErrorf(path, msg)
		}
		return nil, nil, includeErrorf(path, fmt.Sprintf("failed to parse YAML/JSON in %s: %s", path, err))
	}
	return fragmentNode(node), data, nil
}

// fragmentNode returns n, or a null scalar when the parser produced no node.
// A null scalar with an empty value is written as null so preserve mode does
// not emit a blank value for an included empty document.
func fragmentNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		n = documentContent(nil)
	}
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" && n.Value == "" {
		n.Value = "null"
	}
	return n
}

// noDocumentsInStream reports whether err is go-yaml's empty-stream error.
func noDocumentsInStream(err error) bool {
	const msg = "yaml: no documents in stream"
	var loadErrors *yaml.LoadErrors
	if errors.As(err, &loadErrors) {
		if len(loadErrors.Errors) == 0 {
			return false
		}
		for _, e := range loadErrors.Errors {
			if e == nil || e.Message != msg {
				return false
			}
		}
		return true
	}
	var loadErr *yaml.LoadError
	return errors.As(err, &loadErr) && loadErr.Message == msg
}

// documentContent returns the body of a parsed YAML document.
// A document with no content node is a null scalar.
func documentContent(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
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

// IncludedFunc is called when n has been replaced with the content of an included
// file, before the includes in that content are processed. file is relative to the
// pack directory. siteAnchor is the anchor written on the !include itself, or
// empty. An error stops the pack.
type IncludedFunc func(n *yaml.Node, file, siteAnchor string) error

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
	included IncludedFunc  // called for each !include, may be nil
	apply    FragmentApply // called after an included file is parsed, may be nil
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
			return chain.locate(n, err)
		}
		// A path already on the chain is a loop. Reject it before loading so a
		// file that includes itself fails on the first hop.
		if err := chain.enter(absInclude); err != nil {
			return err
		}

		fragment, data, err := loadFileFragment(includePath, baseDir, chroot, chain.loadOpts)
		if err != nil {
			// Leave the target so the error location is the file that wrote the include.
			chain.leave()
			return chain.locate(n, err)
		}
		defer chain.leave()
		fragment = fragmentNode(fragment)
		if chain.apply != nil {
			if err := chain.apply(fragment, absInclude, data); err != nil {
				return err
			}
		}

		// Keep an anchor written on the !include itself (`lint: &lint !include x.yml`).
		// Replacing the node with the fragment would otherwise drop it, and a
		// later alias in another file could not find the name.
		anchor := n.Anchor
		*n = *fragment
		if chain.included != nil {
			if err := chain.included(n, chain.rel(absInclude), anchor); err != nil {
				return err
			}
		}
		if anchor != "" {
			n.Anchor = anchor
		}

		// Paths inside the fragment are resolved relative to the included file,
		// not the file that included it. Process those includes while that file is
		// on the chain so !include, !include-text, and <<include()>> are all expanded.
		return processIncludes(n, filepath.Dir(absInclude), chroot, chain)
	}, baseDir, chroot)
}

// ProcessIncludeTextTag recursively searches for the !include-text tag from the given node
// and replaces the tag node with the raw text content of the included file.
func ProcessIncludeTextTag(n *yaml.Node, baseDir string, chroot string) error {
	return processIncludeTextTag(n, baseDir, chroot, newIncludeChain(chroot))
}

func processIncludeTextTag(n *yaml.Node, baseDir string, chroot string, chain *includeChain) error {
	return HandleCustomTag(n, "!include-text", func(n *yaml.Node, baseDir string, chroot string) error {
		if n.Kind != yaml.ScalarNode {
			return fmt.Errorf("!include-text tag must be used on a scalar value, got %v", n.Kind)
		}

		text, err := LoadFileText(n.Value, baseDir, chroot)
		if err != nil {
			return chain.locate(n, err)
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
// Paths use the same resolution as other includes: a leading / is the chroot
// root, any other path is relative to baseDir, and the result must stay inside
// chroot. A missing file is an error.
//
// This function supports the <<include(file)>> directive syntax, which was
// inspired by CircleCI's orb pack implementation.
//
// Based on CircleCI CLI v1.22.0 maybeIncludeFile:
// https://github.com/CircleCI-Public/circleci-cli/blob/v1.22.0/internal/pack/pack.go
func MaybeIncludeFile(s string, baseDir string, chroot string) (string, error) {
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
		content, err := LoadFileText(s[loc[2]:loc[3]], baseDir, chroot)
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
	return inlineIncludes(node, baseDir, chroot, newIncludeChain(chroot))
}

func inlineIncludes(node *yaml.Node, baseDir, chroot string, chain *includeChain) error {
	if node == nil {
		return nil
	}

	// If we're dealing with a ScalarNode, we can replace the contents.
	// Otherwise, we recurse into the children of the Node.
	if node.Kind == yaml.ScalarNode && node.Value != "" {
		v, err := MaybeIncludeFile(node.Value, baseDir, chroot)
		if err != nil {
			return chain.locate(node, err)
		}
		node.Value = v
	} else {
		for _, child := range node.Content {
			err := inlineIncludes(child, baseDir, chroot, chain)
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
// same options. included, if not nil, is called for each included file. Cycle
// detection and chroot checks are unchanged.
func ProcessIncludesInFileWithOptions(node *yaml.Node, filePath, baseDir, chroot, relBase string, included IncludedFunc, loadOpts ...yaml.Option) error {
	return ProcessIncludesInFileWithApply(node, filePath, baseDir, chroot, relBase, included, nil, loadOpts...)
}

// FragmentApply is called after an included YAML file is parsed and before the
// includes inside that file are processed. absPath is the included file.
// data is the bytes the include loader already read for that file.
type FragmentApply func(n *yaml.Node, absPath string, data []byte) error

// ProcessIncludesInFileWithApply is ProcessIncludesInFileWithOptions with a hook
// that can rewrite each included fragment, for example to apply YAML 1.1 rules
// from that file's own %YAML header. data is the bytes already read for the file.
func ProcessIncludesInFileWithApply(node *yaml.Node, filePath, baseDir, chroot, relBase string, included IncludedFunc, apply FragmentApply, loadOpts ...yaml.Option) error {
	if relBase == "" {
		relBase = chroot
	}
	chain := newIncludeChain(relBase)
	chain.loadOpts = loadOpts
	chain.included = included
	chain.apply = apply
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
	if err := processIncludeTextTag(node, baseDir, chroot, chain); err != nil {
		return err
	}

	// 3. Process <<include()>> directives (backward compat)
	if err := inlineIncludes(node, baseDir, chroot, chain); err != nil {
		return err
	}

	return nil
}

// includeAmbiguousAnchor inserts the alias location into an ambiguity error.
func includeAmbiguousAnchor(err error, path string) (string, bool) {
	var loadErr *yaml.LoadError
	if !errors.As(err, &loadErr) {
		return "", false
	}
	msg := loadErr.Message
	if !strings.HasPrefix(msg, "anchor ") || !strings.Contains(msg, " is ambiguous:") {
		return "", false
	}
	rest := msg[len("anchor "):]
	if len(rest) < 2 || rest[0] != '"' {
		return "", false
	}
	end := strings.IndexByte(rest[1:], '"')
	if end < 0 {
		return "", false
	}
	name := rest[1 : 1+end]
	tail := rest[2+end:]
	loc := path
	if loadErr.Mark.Line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", path, loadErr.Mark.Line, loadErr.Mark.Column)
	}
	return fmt.Sprintf("anchor %q used at %s%s", name, loc, tail), true
}

// includeUnknownAnchor rewrites an unknown-anchor parse error to double quotes
// and a located message, without the YAML/JSON parse prefix.
func includeUnknownAnchor(err error, path string) (string, bool) {
	var loadErr *yaml.LoadError
	if !errors.As(err, &loadErr) {
		return "", false
	}
	msg := loadErr.Message
	const prefix = "unknown anchor "
	if !strings.HasPrefix(msg, prefix) {
		return "", false
	}
	rest := msg[len(prefix):]
	if len(rest) < 2 || (rest[0] != '\'' && rest[0] != '"') {
		return "", false
	}
	quote := rest[0]
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return "", false
	}
	name := rest[1 : 1+end]
	tail := strings.TrimSpace(rest[2+end:])
	loc := path
	if loadErr.Mark.Line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", path, loadErr.Mark.Line, loadErr.Mark.Column)
	}
	if strings.HasPrefix(tail, "in ") {
		body := strings.TrimPrefix(tail, "in ")
		named, reason, found := strings.Cut(body, ": ")
		if found {
			namedLoc := named
			if loadErr.Mark.Line > 0 {
				namedLoc = fmt.Sprintf("%s:%d:%d", named, loadErr.Mark.Line, loadErr.Mark.Column)
			}
			return fmt.Sprintf("unknown anchor %q in %s: %s", name, namedLoc, reason), true
		}
	}
	if tail == "" {
		return fmt.Sprintf("unknown anchor %q in %s", name, loc), true
	}
	return fmt.Sprintf("unknown anchor %q in %s: %s", name, loc, tail), true
}
