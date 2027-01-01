package filetree

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// canonicalize rewrites a resolved tree in place into canonical YAML form: sorted
// keys and block collections. Scalars and custom tags are kept as written, unless
// opts asks for normalized values.
func canonicalize(n *yaml.Node, opts *Options) error {
	switch n.Kind {
	case yaml.MappingNode:
		n.Style = 0
		if customTag(n) == "" {
			n.Tag = tagMap
		}
		// Sort before the keys are rewritten so the order follows the resolved value.
		if err := sortKeys(n); err != nil {
			return err
		}
		if err := spellEmptyKey(n); err != nil {
			return err
		}
	case yaml.SequenceNode:
		n.Style = 0
		if customTag(n) == "" {
			n.Tag = tagSeq
		}
	case yaml.ScalarNode:
		return canonicalizeScalar(n, opts)
	}
	for _, child := range n.Content {
		if err := canonicalize(child, opts); err != nil {
			return err
		}
	}
	return nil
}

// spellEmptyKey writes an empty null key of mapping m as null. go-yaml's writer would
// turn it into "", which is a different key.
func spellEmptyKey(m *yaml.Node) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		if key.Value != "" || key.Style != 0 {
			continue
		}
		id, err := scalarValue(key)
		if err != nil {
			return err
		}
		if id == nil {
			key.Value = "null"
		}
	}
	return nil
}

// canonicalizeScalar leaves a scalar as written unless opts asks for normalized
// values: then 0755 becomes 493, 1.10 becomes 1.1, 1.0 stays 1.0, core tags are applied, and quotes
// are kept only where the value needs them. A scalar with a custom tag is never
// normalized, because only the reader of the tag knows whether !x 1 and !x "1" differ.
func canonicalizeScalar(n *yaml.Node, opts *Options) error {
	if customTag(n) != "" {
		return nil
	}
	value, err := scalarValue(n)
	if err != nil {
		return err
	}
	if v, ok := value.(binaryText); ok {
		n.Tag = tagBinary
		// Folding turned line breaks into spaces, which base64 decoders reject.
		if n.Style&yaml.FoldedStyle != 0 {
			n.Value, n.Style = string(v), 0
		}
		return nil
	}
	if !opts.normalizeValues() {
		return nil
	}
	switch v := value.(type) {
	case string:
		n.Style = 0
		if utf8.ValidString(v) {
			n.Style = stringStyle(v, opts)
		}
		// SetString picks a literal block for multi-line text, and !!binary for
		// text that is not valid UTF-8 (possible through !include-text).
		n.SetString(v)
		return nil
	case nil:
		n.Tag, n.Value = tagNull, "null"
	case bool:
		n.Tag, n.Value = tagBool, strconv.FormatBool(v)
	case int, int64, uint64:
		n.Tag, n.Value = tagInt, fmt.Sprint(v)
	case float64:
		n.Tag, n.Value = tagFloat, formatFloat(v)
	case time.Time:
		n.Tag, n.Value = tagTime, v.Format(time.RFC3339Nano)
	default:
		return nodeError(n, "unexpected scalar type %T", v)
	}
	n.Style = 0
	return nil
}

// formatFloat writes a float so YAML 1.2 core and YAML 1.1 both read it as a float.
// strconv's 'g' form drops the point from a whole number (1.0 becomes 1) and from
// some exponents (1e-7 becomes 1e-07). YAML 1.1 reads 1e-07 as a string.
func formatFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return ".inf"
	case math.IsInf(f, -1):
		return "-.inf"
	case math.IsNaN(f):
		return ".nan"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if strings.Contains(s, ".") {
		return s
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		return s[:i] + ".0" + s[i:]
	}
	return s + ".0"
}

// yaml11Base60 matches numbers such as 12:30:45 and 0:30 that YAML 1.1 reads as base 60.
// yaml11Base60Int rejects a leading zero, so quoting uses this wider pattern.
var yaml11Base60 = regexp.MustCompile(`^[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+(?:\.[0-9_]*)?$`)

// YAML11PlainKeyChanges reports whether a plain scalar s is a YAML 1.1 boolean
// or base-60 number. Pack quotes a file or folder name with that spelling, so a
// plain key written that way would change when it is packed back from a name.
func YAML11PlainKeyChanges(s string) bool {
	if _, ok := yaml11Bool(s); ok {
		return true
	}
	return yaml11Base60.MatchString(s)
}

// stringStyle quotes strings the dumper would write plain although YAML 1.1
// parsers read them as something else. The dumper itself quotes strings that YAML
// 1.2 would misread.
func stringStyle(s string, opts *Options) yaml.Style {
	if strings.Contains(s, "\n") {
		return yaml.DoubleQuotedStyle
	}
	if !YAML11PlainKeyChanges(s) {
		return 0
	}
	if opts != nil && (opts.QuotePreference == "double" || opts.QuotePreference == "legacy") {
		return yaml.DoubleQuotedStyle
	}
	return yaml.SingleQuotedStyle
}

// sortKeys sorts the pairs of a mapping by key.
func sortKeys(m *yaml.Node) error {
	type pair struct {
		id         any
		key, value *yaml.Node
	}
	pairs := make([]pair, 0, len(m.Content)/2)
	for i := 0; i+1 < len(m.Content); i += 2 {
		id, err := scalarValue(m.Content[i])
		if err != nil {
			return err
		}
		pairs = append(pairs, pair{id, m.Content[i], m.Content[i+1]})
	}
	sort.SliceStable(pairs, func(i, j int) bool { return lessKey(pairs[i].id, pairs[j].id) })
	for i, p := range pairs {
		m.Content[2*i], m.Content[2*i+1] = p.key, p.value
	}
	return nil
}

// lessKey orders keys the way go-yaml orders the keys of a Go map: booleans and
// numbers by value, then null, then strings in natural order. Dates and !!binary
// keys, which go-yaml leaves unordered, follow in chronological and text order.
func lessKey(a, b any) bool {
	an, aok := keyNumber(a)
	bn, bok := keyNumber(b)
	if aok && bok && an != bn {
		return an < bn
	}
	if ra, rb := keyRank(a), keyRank(b); ra != rb {
		return ra < rb
	}
	switch a := a.(type) {
	case int: // integers too large for float64 to tell apart
		return a < b.(int)
	case int64:
		return a < b.(int64)
	case uint64:
		return a < b.(uint64)
	case string:
		return lessNatural(a, b.(string))
	case time.Time:
		return a.Before(b.(time.Time))
	case binaryText:
		return a < b.(binaryText)
	}
	return false
}

func keyNumber(v any) (float64, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

func keyRank(v any) int {
	switch v.(type) {
	case bool:
		return 0
	case int, int64:
		return 1
	case uint64:
		return 2
	case float64:
		return 3
	case nil:
		return 4
	case string:
		return 5
	case time.Time:
		return 6
	default:
		return 7
	}
}

// lessNatural compares strings so that digit runs sort by number (item2 before
// item10) and letters sort after other characters.
//
// Adapted from keyList.Less in go-yaml v4.0.0 (internal/libyaml/representer.go).
// Copyright 2011-2019 Canonical Ltd, Copyright 2025 The go-yaml Project
// Contributors. Licensed under the Apache License 2.0; see NOTICE.
func lessNatural(a, b string) bool {
	ar, br := []rune(a), []rune(b)
	digits := false
	for i := 0; i < len(ar) && i < len(br); i++ {
		if ar[i] == br[i] {
			digits = unicode.IsDigit(ar[i])
			continue
		}
		al, bl := unicode.IsLetter(ar[i]), unicode.IsLetter(br[i])
		if al && bl {
			return ar[i] < br[i]
		}
		if al || bl {
			if digits {
				return al
			}
			return bl
		}
		var ai, bi int
		var an, bn int64
		if ar[i] == '0' || br[i] == '0' {
			for j := i - 1; j >= 0 && unicode.IsDigit(ar[j]); j-- {
				if ar[j] != '0' {
					an, bn = 1, 1
					break
				}
			}
		}
		for ai = i; ai < len(ar) && unicode.IsDigit(ar[ai]); ai++ {
			an = an*10 + int64(ar[ai]-'0')
		}
		for bi = i; bi < len(br) && unicode.IsDigit(br[bi]); bi++ {
			bn = bn*10 + int64(br[bi]-'0')
		}
		if an != bn {
			return an < bn
		}
		if ai != bi {
			return ai < bi
		}
		return ar[i] < br[i]
	}
	return len(ar) < len(br)
}
