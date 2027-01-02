package filetree

import (
	"fmt"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"
)

// resolve.go turns a parsed node tree into plain data: aliases expanded, merge
// keys applied, comments and anchors dropped. Canonical YAML and JSON are both
// built from the result. Tags, scalar text, styles, and line numbers are kept so
// that each output decides for itself what to do with them.

const (
	tagNull   = "!!null"
	tagBool   = "!!bool"
	tagInt    = "!!int"
	tagFloat  = "!!float"
	tagTime   = "!!timestamp"
	tagString = "!!str"
	tagBinary = "!!binary"
	TagMerge  = "!!merge"
	tagMap    = "!!map"
	TagSeq    = "!!seq"
)

const quotedStyles = yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle | yaml.LiteralStyle | yaml.FoldedStyle

// resolveNode returns a resolved copy of n. n is not modified, and no node in the
// result is shared, so callers can merge into it and sort it in place. origins is
// updated for the copies.
func ResolveNode(n *yaml.Node, origins *TagOrigins) (*yaml.Node, error) {
	r := &resolver{origins: origins, limits: loaderlimits.New(), expanding: map[*yaml.Node]bool{}}
	out, err := r.resolve(n)
	if err != nil {
		return nil, err
	}
	if len(r.duplicates) > 0 {
		return nil, &yaml.LoadErrors{Errors: r.duplicates}
	}
	return out, nil
}

type resolver struct {
	origins    *TagOrigins
	limits     *loaderlimits.Plugin
	expanding  map[*yaml.Node]bool // anchored nodes currently being expanded
	aliasDepth int
	aliased    int // nodes visited through an alias
	visited    int
	duplicates []*yaml.LoadError // collected so one run reports every duplicate key
	lostTags   []*yaml.Node      // merge sources of the current mapping whose custom tag is lost
}

// entry is one key/value pair of a mapping. The key is resolved; the value is not,
// because a merge can still discard it.
type entry struct {
	key     *yaml.Node
	id      any
	value   *yaml.Node
	aliased bool // reached through a merge alias
}

func (r *resolver) resolve(n *yaml.Node) (*yaml.Node, error) {
	if err := r.count(n); err != nil {
		return nil, err
	}

	out := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Value: n.Value, Style: n.Style, Line: n.Line, Column: n.Column}
	r.origins.Copy(out, n)
	switch n.Kind {
	case yaml.AliasNode:
		if err := r.enterAlias(n); err != nil {
			return nil, err
		}
		defer r.leaveAlias(n)
		return r.resolve(n.Alias)

	case yaml.ScalarNode:
		// Callers handle merge keys before resolving, so "<<" here is only text. Without
		// a tag (from !include-text), scalarValue would load it as a merge key.
		if n.Tag == "" && IsMergeKey(n) {
			out.Tag = tagString
		}
		// Report a value that does not fit its tag (!!int abc) while the caller
		// still knows which file it came from.
		if _, err := ScalarValue(out); err != nil {
			return nil, err
		}
		return out, nil

	case yaml.SequenceNode:
		for _, child := range n.Content {
			item, err := r.resolve(child)
			if err != nil {
				return nil, err
			}
			out.Content = append(out.Content, item)
		}
		return out, nil

	case yaml.MappingNode:
		r.lostTags = nil
		entries, err := r.entries(n)
		if err != nil {
			return nil, err
		}
		r.origins.addMerged(out, r.lostTags)
		index := make(map[any]int, len(entries))
		for _, e := range entries {
			value, err := r.resolveEntryValue(e)
			if err != nil {
				return nil, err
			}
			// Two spellings of one key (1 and 0x1) are the same key: the later value wins.
			if i, ok := index[e.id]; ok {
				out.Content[i], out.Content[i+1] = e.key, value
				continue
			}
			index[e.id] = len(out.Content)
			mappingSet(out, e.key, value)
		}
		return out, nil

	default:
		return nil, nodeError(n, "unexpected node kind %d", n.Kind)
	}
}

func (r *resolver) resolveEntryValue(e entry) (*yaml.Node, error) {
	if e.aliased {
		r.aliasDepth++
		defer func() { r.aliasDepth-- }()
	}
	return r.resolve(e.value)
}

// entries returns the pairs of mapping n with merge keys applied: n's own keys
// first, then keys from each merge source that nothing earlier defined.
func (r *resolver) entries(n *yaml.Node) ([]entry, error) {
	if r.reportDuplicates(n) {
		return nil, nil
	}

	var result []entry
	var sources []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if IsMergeKey(key) {
			if value.Kind == yaml.SequenceNode {
				r.noteLostTag(value)
				sources = value.Content
			} else {
				sources = []*yaml.Node{value}
			}
			continue
		}
		resolved, err := r.resolve(key)
		if err != nil {
			return nil, err
		}
		if resolved.Kind != yaml.ScalarNode {
			return nil, nodeError(key, "cannot use a map or list as a map key")
		}
		id, err := ScalarValue(resolved)
		if err != nil {
			return nil, err
		}
		result = append(result, entry{key: resolved, id: id, value: value})
	}

	defined := make(map[any]bool, len(result))
	for _, e := range result {
		defined[e.id] = true
	}
	for _, source := range sources {
		merged, err := r.mergeSource(source)
		if err != nil {
			return nil, err
		}
		added := len(result)
		for _, e := range merged {
			if !defined[e.id] {
				result = append(result, e)
			}
		}
		for _, e := range result[added:] {
			defined[e.id] = true
		}
	}
	return result, nil
}

// mergeSource returns the pairs contributed by one value of a merge key.
func (r *resolver) mergeSource(n *yaml.Node) ([]entry, error) {
	if err := r.count(n); err != nil {
		return nil, err
	}
	r.noteLostTag(n)
	source := n
	if n.Kind == yaml.AliasNode {
		if err := r.enterAlias(n); err != nil {
			return nil, err
		}
		defer r.leaveAlias(n)
		source = n.Alias
	}
	if source.Kind != yaml.MappingNode {
		return nil, nodeError(n, "map merge requires map or sequence of maps as the value")
	}
	merged, err := r.entries(source)
	if err != nil {
		return nil, err
	}
	if n.Kind == yaml.AliasNode {
		for i := range merged {
			merged[i].aliased = true
		}
	}
	return merged, nil
}

// noteLostTag records merge source n if it has a custom tag or is an alias of a map that
// has one.
func (r *resolver) noteLostTag(n *yaml.Node) {
	source := n
	if n.Kind == yaml.AliasNode {
		source = n.Alias
	}
	if CustomTag(source) != "" {
		r.lostTags = append(r.lostTags, n)
	}
}

func (r *resolver) enterAlias(n *yaml.Node) error {
	if r.expanding[n.Alias] {
		return nodeError(n, "anchor '%s' value contains itself", n.Value)
	}
	r.expanding[n.Alias] = true
	r.aliasDepth++
	return nil
}

func (r *resolver) leaveAlias(n *yaml.Node) {
	r.aliasDepth--
	delete(r.expanding, n.Alias)
}

// count applies go-yaml's default limit on alias expansion, which stops a small
// file from expanding into an enormous document.
func (r *resolver) count(n *yaml.Node) error {
	r.visited++
	if r.aliasDepth > 0 {
		r.aliased++
	}
	if err := r.limits.CheckAlias(r.aliased, r.visited); err != nil {
		return nodeError(n, "%s", err)
	}
	return nil
}

// reportDuplicates records keys written twice in one mapping. Like go-yaml, it
// compares the text of the keys, so 1 and "1" count as duplicates.
func (r *resolver) reportDuplicates(n *yaml.Node) bool {
	type keyText struct {
		kind  yaml.Kind
		value string
	}
	found := false
	lines := make(map[keyText]int, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		text := keyText{key.Kind, key.Value}
		if line, ok := lines[text]; ok {
			r.duplicates = append(r.duplicates, nodeError(key, "mapping key %#v already defined at line %d", key.Value, line))
			found = true
			continue
		}
		lines[text] = key.Line
	}
	return found
}

func IsMergeKey(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	return n.ShortTag() == TagMerge || n.Tag == "" && n.Value == "<<" && n.Style&quotedStyles == 0
}

func nodeError(n *yaml.Node, format string, args ...any) *yaml.LoadError {
	return &yaml.LoadError{
		Stage:   yaml.ConstructorStage,
		Mark:    yaml.Mark{Line: n.Line, Column: n.Column},
		Message: fmt.Sprintf(format, args...),
	}
}

// binaryText is the base64 text of a !!binary scalar without whitespace. The text
// is never decoded. It is a separate type so that a !!binary key and a string key
// with the same text stay different keys.
type binaryText string

// scalarValue returns the value of a scalar: nil, bool, int, int64, uint64,
// float64, time.Time, string, or binaryText. A scalar with any other
// tag is a string.
//
// go-yaml does not export its rules for reading numbers, booleans, and dates, so
// those scalars are loaded one at a time to read them exactly as go-yaml does.
func ScalarValue(n *yaml.Node) (any, error) {
	tag := n.ShortTag()
	if n.Tag == "" {
		tag = "" // !include-text leaves its node untagged: the type comes from the text
	}
	switch tag {
	case "", tagNull, tagBool, tagInt, tagFloat, tagTime:
		var v any
		err := n.Load(&v)
		return v, err
	case tagBinary:
		return binaryText(strings.Join(strings.FieldsFunc(n.Value, unicode.IsSpace), "")), nil
	default:
		return n.Value, nil
	}
}
