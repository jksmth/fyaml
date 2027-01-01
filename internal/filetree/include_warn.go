package filetree

import (
	"fmt"

	"github.com/jksmth/fyaml/v2/internal/include"
	"go.yaml.in/yaml/v4"
)

// HasInclude reports whether n contains include syntax that pack would process:
// an !include or !include-text tag, or a scalar with a <<include(path)>> directive.
func HasInclude(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if includeSyntax(n) {
		return true
	}
	for _, child := range n.Content {
		if HasInclude(child) {
			return true
		}
	}
	return false
}

// includeSyntax reports whether n itself is include syntax pack would process.
func includeSyntax(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	switch n.Tag {
	case "!include", "!include-text":
		return true
	}
	return n.Kind == yaml.ScalarNode && include.ContainsIncludeDirective(n.Value)
}

// warnDisabledIncludes logs include syntax that is left untouched because
// includes are disabled (--includes=false). Nodes are not modified, so
// the packed bytes stay the same and the command still exits 0.
//
// A warning is one occurrence: an !include or !include-text tag, or a scalar
// that contains one or more <<include(path)>> directives. That is every scalar
// MaybeIncludeFile would rewrite when the flag is on.
func warnDisabledIncludes(n *yaml.Node, file string, opts *Options) {
	if n == nil || opts == nil {
		return
	}
	if includeSyntax(n) {
		switch n.Tag {
		case "!include", "!include-text":
			opts.log().Warnf("%s at %s requires --includes to process it", n.Tag, nodeAt(file, n))
		default:
			opts.log().Warnf("<<include()>> at %s requires --includes to process it", nodeAt(file, n))
		}
	}
	for _, child := range n.Content {
		warnDisabledIncludes(child, file, opts)
	}
}

func nodeAt(file string, n *yaml.Node) string {
	if n != nil && n.Line > 0 {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return file
}
