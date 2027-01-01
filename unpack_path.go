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
	kind splitSegKind
	key  string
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

// parseSplitPath parses a dotted --split path into a segment AST.
// Each segment is a field, *, a quoted field in brackets, a group-by list
// form, or a positional list form. List forms parse here and are rejected
// in Unpack before planning.
func parseSplitPath(path string) ([]splitSeg, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	var segs []splitSeg
	rest := path
	needSeg := true
	for rest != "" {
		seg, next, nextNeed, err := parseSplitToken(path, rest, needSeg)
		if err != nil {
			return nil, err
		}
		if seg != nil {
			segs = append(segs, *seg)
		}
		rest = next
		needSeg = nextNeed
	}
	if needSeg || len(segs) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return segs, nil
}

func parseSplitToken(path, rest string, needSeg bool) (*splitSeg, string, bool, error) {
	if rest[0] == '.' {
		if needSeg || len(rest) == 1 {
			return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
		}
		return nil, rest[1:], true, nil
	}
	if rest[0] == '[' {
		seg, next, err := parseBracketSeg(path, rest)
		if err != nil {
			return nil, "", false, err
		}
		return &seg, next, false, nil
	}
	if !needSeg {
		return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if rest[0] == '*' {
		seg := splitSeg{kind: segWild}
		return &seg, rest[1:], false, nil
	}
	end := strings.IndexAny(rest, ".[")
	if end < 0 {
		end = len(rest)
	}
	key := rest[:end]
	if key == "" || key == "**" {
		return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	seg := splitSeg{kind: segField, key: key}
	return &seg, rest[end:], false, nil
}

func parseBracketSeg(path, rest string) (splitSeg, string, error) {
	inner := rest[1:]
	if inner == "" {
		return splitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if inner[0] == ']' {
		return splitSeg{kind: segPositional}, inner[1:], nil
	}
	if inner[0] == '"' || inner[0] == '\'' {
		return parseQuotedField(path, inner)
	}
	end := strings.IndexByte(inner, ']')
	if end < 0 {
		return splitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := inner[:end]
	if key == "" {
		return splitSeg{kind: segPositional}, inner[end+1:], nil
	}
	return splitSeg{kind: segGroupBy, key: key}, inner[end+1:], nil
}

func parseQuotedField(path, quoted string) (splitSeg, string, error) {
	quote := quoted[0]
	end := strings.IndexByte(quoted[1:], quote)
	if end < 0 {
		return splitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := quoted[1 : 1+end]
	after := quoted[1+end+1:]
	if !strings.HasPrefix(after, "]") {
		return splitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return splitSeg{kind: segField, key: key}, after[1:], nil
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
