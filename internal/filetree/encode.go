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
		value, err := scalarValue(n)
		if err != nil {
			return err
		}
		return writeJSONValue(buf, value)
	}
}

// writeJSONObject writes a mapping with its keys sorted by the same resolved-value
// string JSON used before: fmt.Sprint of the key's resolved value. Sorting by the
// written spelling would change that order. JSON keys are strings, so keys whose
// resolved values Sprint to the same text (1 and "1", or 1 and 1.0) become one
// key; the later value wins, and the written key is the spelling of that later key.
func writeJSONObject(buf *bytes.Buffer, n *yaml.Node, opts *Options) error {
	values := make(map[string]*yaml.Node, len(n.Content)/2)
	texts := make(map[string]string, len(n.Content)/2)
	keys := make([]string, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		keyNode := n.Content[i]
		id, err := scalarValue(keyNode)
		if err != nil {
			return err
		}
		text, err := jsonKeySpelling(keyNode, opts)
		if err != nil {
			return err
		}
		key := fmt.Sprint(id)
		if _, ok := values[key]; !ok {
			keys = append(keys, key)
		}
		values[key] = n.Content[i+1]
		texts[key] = text
	}
	sort.Strings(keys)

	buf.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeJSONValue(buf, texts[key]); err != nil {
			return err
		}
		buf.WriteByte(':')
		if err := writeJSON(buf, values[key], opts); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

// jsonKeySpelling returns the JSON string for a mapping key. The default is the
// source text without YAML quotes. NormalizeValues uses the spelling canonical
// YAML writes for that key.
func jsonKeySpelling(n *yaml.Node, opts *Options) (string, error) {
	if !opts.normalizeValues() {
		return n.Value, nil
	}
	key := *n
	if err := canonicalizeScalar(&key, opts); err != nil {
		return "", err
	}
	return key.Value, nil
}

func writeJSONValue(buf *bytes.Buffer, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buf.Write(b)
	return nil
}
