package filetree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// EncodeYAML writes the tree returned by Marshal as YAML. In canonical mode the
// tree is rewritten in place first; in preserve mode it is written as it is.
func EncodeYAML(node *yaml.Node, opts *Options) ([]byte, error) {
	if node != nil && opts.canonical() {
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

// EncodeJSON writes the tree returned by Marshal as JSON. Tags are dropped,
// with a warning for each custom tag. Only the indent is taken from opts.
func EncodeJSON(node *yaml.Node, opts *Options) ([]byte, error) {
	if node == nil {
		return []byte("null"), nil
	}
	if !opts.canonical() {
		// Preserve mode still holds aliases and merge keys, which JSON cannot express.
		resolved, err := resolveNode(node, opts.origins())
		if err != nil {
			return nil, fmt.Errorf("failed to decode node for JSON: %w", err)
		}
		node = resolved
	}

	warnDroppedTags(node, opts, true)

	if err := checkJSONValues(node, opts.origins()); err != nil {
		return nil, err
	}

	var compact, out bytes.Buffer
	if err := writeJSON(&compact, node); err != nil {
		return nil, err
	}
	if err := json.Indent(&out, compact.Bytes(), "", strings.Repeat(" ", opts.EffectiveIndent())); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// checkJSONValues reports the first scalar value that JSON cannot represent.
// Mapping keys are skipped: JSON keys are strings, so a key that resolves to
// infinity or NaN is written with the same key-to-string rule as other keys.
func checkJSONValues(n *yaml.Node, origins *tagOrigins) error {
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
			file = origins.files[n]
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
	v, err := scalarValue(n)
	if err != nil {
		return false
	}
	f, ok := v.(float64)
	return ok && (math.IsInf(f, 0) || math.IsNaN(f))
}

func writeJSON(buf *bytes.Buffer, n *yaml.Node) error {
	switch n.Kind {
	case yaml.MappingNode:
		return writeJSONObject(buf, n)
	case yaml.SequenceNode:
		buf.WriteByte('[')
		for i, child := range n.Content {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJSON(buf, child); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
		return nil
	default:
		value, err := scalarValue(n)
		if err != nil {
			return err
		}
		return writeJSONValue(buf, value)
	}
}

// writeJSONObject writes a mapping with its keys sorted. JSON keys are strings, so
// keys that differ only by type (1 and "1") become one key; the later value wins.
func writeJSONObject(buf *bytes.Buffer, n *yaml.Node) error {
	values := make(map[string]*yaml.Node, len(n.Content)/2)
	keys := make([]string, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		id, err := scalarValue(n.Content[i])
		if err != nil {
			return err
		}
		key := fmt.Sprint(id)
		if _, ok := values[key]; !ok {
			keys = append(keys, key)
		}
		values[key] = n.Content[i+1]
	}
	sort.Strings(keys)

	buf.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeJSONValue(buf, key); err != nil {
			return err
		}
		buf.WriteByte(':')
		if err := writeJSON(buf, values[key]); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

func writeJSONValue(buf *bytes.Buffer, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buf.Write(b)
	return nil
}
