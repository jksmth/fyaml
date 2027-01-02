// Package testutil holds unpack test helpers shared by the root package and internal/unpack.
package testutil

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
)

func WriteInput(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func Dest(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "out")
}

func DecodeValue(t *testing.T, data []byte) any {
	t.Helper()
	docs, err := filetree.DecodeDocuments(data, "test.yml", "auto", nil)
	if err != nil {
		t.Fatalf("decode: %v\n%s", err, data)
	}
	if len(docs) == 0 {
		return nil
	}
	return nodeValue(docs[0])
}

func nodeValue(n *yaml.Node) any {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return nodeValue(n.Alias)
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = nodeValue(n.Content[i+1])
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, child := range n.Content {
			out[i] = nodeValue(child)
		}
		return out
	default:
		return n.Value
	}
}

var commentPattern = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)

func CommentTexts(data []byte) []string {
	var out []string
	for _, c := range commentPattern.FindAllString(string(data), -1) {
		out = append(out, strings.TrimSpace(c))
	}
	sort.Strings(out)
	return out
}
