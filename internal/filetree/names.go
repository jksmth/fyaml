package filetree

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/include"
)

var (
	yamlFileName   = regexp.MustCompile(`.+\.(yml|yaml|json)$`)
	dotName        = regexp.MustCompile(`^\..+`)
	parentFileName = regexp.MustCompile(`^@.*\.(yml|yaml|json)$`)
)

func PathLess(a, b string) bool {
	return filepath.ToSlash(a) < filepath.ToSlash(b)
}

func IsYAMLFileName(name string) bool {
	return yamlFileName.MatchString(name)
}

func IsDotName(name string) bool {
	return dotName.MatchString(name)
}

func IsParentFileName(name string) bool {
	return parentFileName.MatchString(name)
}

func ParentFileName(ext string) string {
	return "@" + ext
}

func KeyFromFileName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func newScalarKey(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

// DerivedKey returns the key node pack writes for a file or folder name.
func DerivedKey(name string, opts *Options) *yaml.Node {
	key := newScalarKey(name)
	key.Style = StringStyle(name, opts)
	return key
}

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

func nodeAt(file string, n *yaml.Node) string {
	if n != nil && n.Line > 0 {
		return fmt.Sprintf("%s:%d:%d", file, n.Line, n.Column)
	}
	return file
}

type keyID func(key *yaml.Node) any

func keyValue(key *yaml.Node) any {
	if key != nil && key.Kind == yaml.AliasNode && key.Alias != nil {
		return keyValue(key.Alias)
	}
	value, err := ScalarValue(key)
	if err != nil {
		return key.Value
	}
	return value
}

type KeyWriter struct {
	Key   *yaml.Node
	Order int
}

type MergeContrib struct {
	Key   *yaml.Node
	Val   *yaml.Node
	Order int
}

func mappingSet(m *yaml.Node, keyNode, valNode *yaml.Node) {
	m.Content = append(m.Content, keyNode, valNode)
}
