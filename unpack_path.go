package fyaml

import (
	"fmt"
	"strings"
)

// splitSegKind is the kind of one --split path segment.
type splitSegKind int

const (
	segField splitSegKind = iota
	segWild
	segGroupBy
	segPositional
)

// splitSeg is one segment of a --split path.
// Field and wild segments match map keys. Group-by and positional segments
// are the list forms groups[name], rules[labels.severity] and items[].
type splitSeg struct {
	kind   splitSegKind
	key    string
	quoted bool
}

func (s splitSeg) matches(key string) bool {
	switch s.kind {
	case segWild:
		return true
	case segField:
		return s.key == key
	default:
		return false
	}
}

func (s splitSeg) String() string {
	switch s.kind {
	case segWild:
		return "*"
	case segPositional:
		return "[]"
	case segGroupBy:
		return "[" + s.key + "]"
	}
	if s.quoted || strings.ContainsAny(s.key, ".[]*\"'") {
		return fmt.Sprintf("%q", s.key)
	}
	return s.key
}

func formatSplitPath(segs []splitSeg) string {
	parts := make([]string, len(segs))
	for i, s := range segs {
		parts[i] = s.String()
	}
	return strings.Join(parts, ".")
}

// parseSplitPath parses a dotted --split path into a segment AST.
// Each segment is a field, *, a quoted field in brackets, a group-by list
// form, or a positional list form. List forms parse here and are rejected
// later, at plan time.
func parseSplitPath(path string) ([]splitSeg, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	var segs []splitSeg
	i := 0
	needSeg := true
	for i < len(path) {
		seg, n, nextNeed, err := parseSplitToken(path, i, needSeg)
		if err != nil {
			return nil, err
		}
		if seg != nil {
			segs = append(segs, *seg)
		}
		i = n
		needSeg = nextNeed
	}
	if needSeg || len(segs) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return segs, nil
}

func parseSplitToken(path string, i int, needSeg bool) (*splitSeg, int, bool, error) {
	if path[i] == '.' {
		if needSeg || i+1 == len(path) {
			return nil, 0, false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
		}
		return nil, i + 1, true, nil
	}
	if path[i] == '[' {
		seg, n, err := parseBracketSeg(path, i)
		if err != nil {
			return nil, 0, false, err
		}
		return &seg, n, false, nil
	}
	if !needSeg {
		return nil, 0, false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if path[i] == '*' {
		seg := splitSeg{kind: segWild}
		return &seg, i + 1, false, nil
	}
	start := i
	for i < len(path) && path[i] != '.' && path[i] != '[' {
		i++
	}
	key := path[start:i]
	if key == "" || key == "**" {
		return nil, 0, false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	seg := splitSeg{kind: segField, key: key}
	return &seg, i, false, nil
}

func parseBracketSeg(path string, i int) (splitSeg, int, error) {
	rest := path[i+1:]
	if rest == "" {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if rest[0] == ']' {
		return splitSeg{kind: segPositional}, i + 2, nil
	}
	if rest[0] == '"' || rest[0] == '\'' {
		return parseQuotedField(path, i, rest)
	}
	close := strings.IndexByte(rest, ']')
	if close < 0 {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	inner := rest[:close]
	if inner == "" {
		return splitSeg{kind: segPositional}, i + 2 + close, nil
	}
	return splitSeg{kind: segGroupBy, key: inner}, i + 2 + close, nil
}

func parseQuotedField(path string, i int, rest string) (splitSeg, int, error) {
	quote := rest[0]
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := rest[1 : 1+end]
	after := rest[1+end+1:]
	if !strings.HasPrefix(after, "]") {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	consumed := i + 1 + 1 + end + 1 + 1
	return splitSeg{kind: segField, key: key, quoted: true}, consumed, nil
}

func splitPathMatches(path []string, spec []splitSeg) bool {
	if len(path) != len(spec) {
		return false
	}
	for i, seg := range spec {
		if !seg.matches(path[i]) {
			return false
		}
	}
	return true
}

func splitPathHasPrefix(path []string, spec []splitSeg) bool {
	if len(path) >= len(spec) {
		return false
	}
	for i, key := range path {
		if !spec[i].matches(key) {
			return false
		}
	}
	return true
}
