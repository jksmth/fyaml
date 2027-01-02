package filetree

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// CheckPackedYAML reports whether data is valid YAML whose mapping keys are
// unique by type and value. 1 and "1" may both appear, matching canonical
// output when those keys come from different files. Aliases must follow their
// anchors, which the loader already requires.
func CheckPackedYAML(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	for {
		var doc yaml.Node
		if err := loader.Load(&doc); err != nil {
			if err == io.EOF {
				break
			}
			var loadErr *yaml.LoadError
			if errors.As(err, &loadErr) {
				if msg, ok := formatUnknownAnchor(loadErr.Message, "", loadErr.Mark.Line, loadErr.Mark.Column); ok {
					return errors.New(msg)
				}
			}
			return err
		}
		if err := uniqueMappingKeys(&doc); err != nil {
			return err
		}
	}
	return constructPackedYAML(data)
}

// constructPackedYAML reloads data into plain values so construct errors such as
// invalid !!binary still fail. Duplicate-key errors are ignored here because
// uniqueMappingKeys already compared keys by type and value.
func constructPackedYAML(data []byte) error {
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	for {
		var v any
		if err := loader.Load(&v); err != nil {
			if err == io.EOF {
				return nil
			}
			if strings.Contains(err.Error(), "already defined") {
				return nil
			}
			return err
		}
	}
}

func uniqueMappingKeys(n *yaml.Node) error {
	if key, first := duplicateKey(n, keyValue); key != nil {
		return fmt.Errorf("mapping key %q already defined at line %d", key.Value, first.Line)
	}
	return nil
}

// rejectDuplicateKeys reports a mapping key repeated in one document. Keys match
// by text, the same rule canonical mode uses when it resolves a document, so 1
// and "1" are the same key and 1 and 0x1 are not.
func RejectDuplicateKeys(n *yaml.Node, filePath, anchorPath string) error {
	key, first := duplicateKey(n, func(key *yaml.Node) any {
		if key == nil {
			return nil
		}
		return [2]any{key.Kind, key.Value}
	})
	if key == nil {
		return nil
	}
	return formatYAMLError(&yaml.LoadErrors{Errors: []*yaml.LoadError{{
		Mark:    yaml.Mark{Line: key.Line, Column: key.Column},
		Message: fmt.Sprintf("mapping key %#v already defined at line %d", key.Value, first.Line),
	}}}, filePath, anchorPath)
}

// DuplicateKey returns the first mapping key in n that pack would reject as a
// repeat in either mode, and the earlier key it repeats. Preserve mode compares
// type and value, so 1 and 0x1 are the same key. Canonical mode compares text, so
// 1 and "1" are the same key. Both results are nil if no key repeats.
func DuplicateKey(n *yaml.Node) (key, first *yaml.Node) {
	if key, first = duplicateKey(n, keyValue); key != nil {
		return key, first
	}
	return duplicateKey(n, func(key *yaml.Node) any { return [2]any{key.Kind, key.Value} })
}

func duplicateKey(n *yaml.Node, id keyID) (key, first *yaml.Node) {
	if n == nil {
		return nil, nil
	}
	if n.Kind == yaml.MappingNode {
		seen := make(map[any]*yaml.Node, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			if first, ok := seen[id(key)]; ok {
				return key, first
			}
			seen[id(key)] = key
		}
	}
	for _, child := range n.Content {
		if key, first := duplicateKey(child, id); key != nil {
			return key, first
		}
	}
	return nil, nil
}

// EncodeYAML writes the tree returned by Marshal as YAML. In canonical mode the
// tree is rewritten in place first; in preserve mode it is written as it is.
func EncodeYAML(node *yaml.Node, opts *Options) ([]byte, error) {
	if node != nil && opts.Canonical() {
		warnDroppedTags(node, opts, false)
		if err := canonicalize(node, opts); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	dumper, err := yaml.NewDumper(&buf, opts.DumperOptions()...)
	if err != nil {
		return nil, err
	}
	if err := dumper.Dump(node); err != nil {
		_ = dumper.Close()
		return nil, err
	}
	if err := dumper.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// JSONValueError reports a YAML value that JSON cannot write. The message names
// the value as written and where it is, so callers show it without extra context.
type JSONValueError struct{ value, at string }

func (e *JSONValueError) Error() string {
	return fmt.Sprintf("%s at %s cannot be written as JSON (JSON has no infinity or NaN)", e.value, e.at)
}

// JSONKeyError reports two mapping keys that would write the same JSON string.
// Canonical YAML can still write those as two keys, such as 1 and "1". JSON
// fails instead of dropping one of the values.
type JSONKeyError struct{ key, at, otherAt string }

func (e *JSONKeyError) Error() string {
	return fmt.Sprintf("JSON key %q at %s is already written for the key at %s", e.key, e.at, e.otherAt)
}

// EncodeJSON writes the tree returned by Marshal as JSON. Tags are dropped,
// with a warning for each custom tag. Only the indent is taken from opts.
func EncodeJSON(node *yaml.Node, opts *Options) ([]byte, error) {
	if node == nil {
		return []byte("null"), nil
	}
	if !opts.Canonical() {
		// Preserve mode still holds aliases and merge keys, which JSON cannot express.
		resolved, err := ResolveNode(node, opts.Origins())
		if err != nil {
			return nil, fmt.Errorf("failed to decode node for JSON: %w", err)
		}
		node = resolved
	}

	warnDroppedTags(node, opts, true)

	if err := checkJSONValues(node, opts.Origins()); err != nil {
		return nil, err
	}

	var compact, out bytes.Buffer
	if err := writeJSON(&compact, node, opts); err != nil {
		return nil, err
	}
	if err := json.Indent(&out, compact.Bytes(), "", strings.Repeat(" ", opts.EffectiveIndent())); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// checkJSONValues reports the first scalar value that JSON cannot represent.
// Mapping keys are skipped: JSON keys are strings, so a key that resolves to
// infinity or NaN is written with the same key spelling as other keys. By
// default that spelling is the source text; NormalizeValues uses the canonical
// YAML spelling.
func checkJSONValues(n *yaml.Node, origins *TagOrigins) error {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if err := checkJSONValues(n.Content[i+1], origins); err != nil {
				return err
			}
		}
		return nil
	case yaml.SequenceNode:
		for _, child := range n.Content {
			if err := checkJSONValues(child, origins); err != nil {
				return err
			}
		}
		return nil
	}
	if jsonNonFinite(n) {
		file := ""
		if origins != nil {
			file = origins.Files[n]
		}
		return &JSONValueError{value: n.Value, at: nodeAt(file, n)}
	}
	return nil
}

// jsonNonFinite reports whether n resolves to infinity or NaN.
func jsonNonFinite(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	v, err := ScalarValue(n)
	if err != nil {
		return false
	}
	f, ok := v.(float64)
	return ok && (math.IsInf(f, 0) || math.IsNaN(f))
}

func writeJSON(buf *bytes.Buffer, n *yaml.Node, opts *Options) error {
	switch n.Kind {
	case yaml.MappingNode:
		return writeJSONObject(buf, n, opts)
	case yaml.SequenceNode:
		buf.WriteByte('[')
		for i, child := range n.Content {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJSON(buf, child, opts); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
		return nil
	default:
		value, err := ScalarValue(n)
		if err != nil {
			return err
		}
		return writeJSONValue(buf, value)
	}
}

// writeJSONObject writes a mapping with the same keys and order as canonical YAML.
// Keys keep canonical identity, so 1 and 1.0 stay apart, and they sort with lessKey.
// If two keys would write the same JSON string, the object is rejected.
func writeJSONObject(buf *bytes.Buffer, n *yaml.Node, opts *Options) error {
	type entry struct {
		id         any
		key, value *yaml.Node
		text       string
	}
	entries := make([]entry, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		keyNode := n.Content[i]
		id, err := ScalarValue(keyNode)
		if err != nil {
			return err
		}
		text, err := jsonKeySpelling(keyNode, opts)
		if err != nil {
			return err
		}
		entries = append(entries, entry{id, keyNode, n.Content[i+1], text})
	}
	sort.SliceStable(entries, func(i, j int) bool { return lessKey(entries[i].id, entries[j].id) })

	seen := make(map[string]*yaml.Node, len(entries))
	buf.WriteByte('{')
	for i, e := range entries {
		if prev, ok := seen[e.text]; ok {
			return &JSONKeyError{key: e.text, at: jsonNodeAt(opts, e.key), otherAt: jsonNodeAt(opts, prev)}
		}
		seen[e.text] = e.key
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeJSONValue(buf, e.text); err != nil {
			return err
		}
		buf.WriteByte(':')
		if err := writeJSON(buf, e.value, opts); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

// jsonKeySpelling returns the JSON string for a mapping key. The default is the
// spelling canonical YAML writes: source text, or null for an empty null key.
// NormalizeValues uses the normalized canonical spelling.
func jsonKeySpelling(n *yaml.Node, opts *Options) (string, error) {
	key := *n
	if !opts.NormalizeValuesOn() {
		if key.Value == "" && key.Style == 0 {
			id, err := ScalarValue(&key)
			if err != nil {
				return "", err
			}
			if id == nil {
				return "null", nil
			}
		}
		return key.Value, nil
	}
	if err := canonicalizeScalar(&key, opts); err != nil {
		return "", err
	}
	return key.Value, nil
}

func jsonNodeAt(opts *Options, n *yaml.Node) string {
	file := ""
	if origins := opts.Origins(); origins != nil {
		file = origins.Files[n]
	}
	if at := nodeAt(file, n); at != "" {
		return at
	}
	return "an unknown location"
}

func writeJSONValue(buf *bytes.Buffer, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buf.Write(b)
	return nil
}
