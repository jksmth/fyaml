package filetree

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

// YAML binary tags. go-yaml stores the short form on parsed nodes; the long
// form is accepted so a node built with the full tag is handled the same way.
const (
	binaryTagShort = "!!binary"
	binaryTagLong  = "tag:yaml.org,2002:binary"
)

// binaryScalar is a !!binary value that was not decoded to raw bytes.
// YAML output repeats the original base64 text and tag. JSON output is that
// text with whitespace removed, so a block scalar is still valid base64.
type binaryScalar struct {
	value string
	style yaml.Style
}

func (b binaryScalar) MarshalYAML() (interface{}, error) {
	value, style := b.value, b.style
	// A folded block turns line breaks into spaces. Those spaces are not
	// ignored by a base64 decoder, so emitting the folded text makes preserve
	// mode reject the document. Emit the compact base64 instead. Literal
	// blocks keep their newlines; decoders ignore those.
	if style&yaml.FoldedStyle != 0 {
		value = stripBinarySpace(value)
		style = yaml.TaggedStyle
	}
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   binaryTagShort,
		Value: value,
		Style: style,
	}, nil
}

func (b binaryScalar) MarshalJSON() ([]byte, error) {
	return json.Marshal(b.jsonText())
}

// String is the JSON object-key form. normalizeKeys prints map keys with %v,
// and encoding/json then quotes that string.
func (b binaryScalar) String() string {
	return b.jsonText()
}

func (b binaryScalar) jsonText() string {
	return stripBinarySpace(b.value)
}

func stripBinarySpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func isBinaryTag(tag string) bool {
	return tag == binaryTagShort || tag == binaryTagLong
}

func isBinaryScalar(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && isBinaryTag(n.Tag)
}

// DecodePreservingBinary decodes node into a Go value.
// !!binary scalars are left as binaryScalar values so later YAML and JSON
// encoding can keep the original base64 text. Every other value is decoded
// with yaml.Node.Load, including documents that contain no binary at all.
// The input node is not modified. Alias targets are cloned before rewriting
// so a shared anchor from the cross-file registry stays intact.
func DecodePreservingBinary(node *yaml.Node) (interface{}, error) {
	if node == nil {
		return nil, nil
	}
	if !containsBinary(node, map[*yaml.Node]bool{}) {
		var content interface{}
		if err := node.Load(&content); err != nil {
			return nil, err
		}
		return content, nil
	}

	cloned := cloneNode(node, map[*yaml.Node]*yaml.Node{})
	masks := newBinaryMasks()
	maskBinary(cloned, masks, map[*yaml.Node]bool{})

	var content interface{}
	if err := cloned.Load(&content); err != nil {
		return nil, err
	}
	return unmask(content, masks.nodes), nil
}

func containsBinary(n *yaml.Node, seen map[*yaml.Node]bool) bool {
	if n == nil || seen[n] {
		return false
	}
	seen[n] = true
	if isBinaryScalar(n) {
		return true
	}
	if n.Alias != nil && containsBinary(n.Alias, seen) {
		return true
	}
	for _, child := range n.Content {
		if containsBinary(child, seen) {
			return true
		}
	}
	return false
}

func cloneNode(n *yaml.Node, seen map[*yaml.Node]*yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if c, ok := seen[n]; ok {
		return c
	}
	c := *n
	seen[n] = &c
	if n.Content != nil {
		c.Content = make([]*yaml.Node, len(n.Content))
		for i, child := range n.Content {
			c.Content[i] = cloneNode(child, seen)
		}
	}
	if n.Alias != nil {
		c.Alias = cloneNode(n.Alias, seen)
	}
	return &c
}

// binaryMasks assigns each binary scalar a private string placeholder so
// yaml.Node.Load will not base64-decode it. Placeholders use a NUL prefix,
// which YAML scalars in real documents do not contain.
type binaryMasks struct {
	seq   int
	nodes map[string]binaryScalar
}

func newBinaryMasks() *binaryMasks {
	return &binaryMasks{nodes: make(map[string]binaryScalar)}
}

func (m *binaryMasks) placeholder(n *yaml.Node) string {
	m.seq++
	id := fmt.Sprintf("\x00fyaml-binary-%d", m.seq)
	m.nodes[id] = binaryScalar{value: n.Value, style: n.Style}
	return id
}

func maskBinary(n *yaml.Node, masks *binaryMasks, seen map[*yaml.Node]bool) {
	if n == nil || seen[n] {
		return
	}
	seen[n] = true
	if isBinaryScalar(n) {
		// Capture value and style before the node is rewritten as a string.
		id := masks.placeholder(n)
		n.Tag = "!!str"
		n.Style = 0
		n.Value = id
		return
	}
	if n.Alias != nil {
		maskBinary(n.Alias, masks, seen)
	}
	for _, child := range n.Content {
		maskBinary(child, masks, seen)
	}
}

func unmask(v interface{}, masks map[string]binaryScalar) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		return unmaskStringMap(val, masks)
	case map[interface{}]interface{}:
		result := make(map[interface{}]interface{}, len(val))
		for k, child := range val {
			result[unmask(k, masks)] = unmask(child, masks)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, elem := range val {
			result[i] = unmask(elem, masks)
		}
		return result
	case string:
		if b, ok := masks[val]; ok {
			return b
		}
		return val
	default:
		return v
	}
}

// unmaskStringMap keeps a string-keyed map when every key is an ordinary
// string. A !!binary key is masked as a string before Load, so it has to be
// put back and the map widened to map[interface{}]interface{}.
func unmaskStringMap(val map[string]interface{}, masks map[string]binaryScalar) interface{} {
	for k := range val {
		if _, ok := masks[k]; ok {
			result := make(map[interface{}]interface{}, len(val))
			for key, child := range val {
				result[unmask(key, masks)] = unmask(child, masks)
			}
			return result
		}
	}
	result := make(map[string]interface{}, len(val))
	for k, child := range val {
		result[k] = unmask(child, masks)
	}
	return result
}
