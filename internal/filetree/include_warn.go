package filetree

import (
	"fmt"

	"github.com/jksmth/fyaml/v2/internal/include"
	"go.yaml.in/yaml/v4"
)

// warnDisabledIncludes logs include syntax that is left untouched because
// includes are disabled (--enable-includes=false). Nodes are not modified, so
// the packed bytes stay the same and the command still exits 0.
//
// A warning is one occurrence: an !include or !include-text tag, or a scalar
// that contains one or more <<include(path)>> directives. That is every scalar
// MaybeIncludeFile would rewrite when the flag is on.
func warnDisabledIncludes(n *yaml.Node, file string, opts *Options) {
	if n == nil || opts == nil {
		return
	}
	switch n.Tag {
	case "!include", "!include-text":
		opts.log().Warnf("%s at %s requires --enable-includes to process it", n.Tag, includeAt(file, n))
	default:
		if n.Kind == yaml.ScalarNode && include.ContainsIncludeDirective(n.Value) {
			opts.log().Warnf("<<include()>> at %s requires --enable-includes to process it", includeAt(file, n))
		}
	}
	for _, child := range n.Content {
		warnDisabledIncludes(child, file, opts)
	}
}

func includeAt(file string, n *yaml.Node) string {
	if n != nil && n.Line > 0 {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return file
}
