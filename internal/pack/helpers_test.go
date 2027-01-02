package pack

import (
	"testing"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"go.yaml.in/yaml/v4"
)

func canonicalOf(t *testing.T, src string, opts *Options) (yamlOut, jsonOut string) {
	t.Helper()
	resolved, err := filetree.ResolveNode(parseContent(t, src), nil)
	assertNoError(t, err)
	j, err := filetree.EncodeJSON(resolved, opts)
	assertNoError(t, err)
	y, err := filetree.EncodeYAML(resolved, opts)
	assertNoError(t, err)
	return string(y), string(j)
}

func parseContent(t *testing.T, src string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	assertNoError(t, yaml.Load([]byte(src), &doc))
	return doc.Content[0]
}

// canonicalOf returns src resolved and written as canonical YAML and as JSON.
