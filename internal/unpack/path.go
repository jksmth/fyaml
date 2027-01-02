package unpack

import (
	"fmt"
	"strings"
)

// SplitSegKind is the kind of one --split path segment.
type SplitSegKind int

const (
	SegField SplitSegKind = iota
	SegWild
	SegGroupBy
	SegPositional
)

// SplitSeg is one segment of a --split path.
// Field and wild segments match map keys. Group-by and positional segments
// are the list forms groups[name], rules[labels.severity] and items[].
type SplitSeg struct {
	Kind SplitSegKind
	Key  string
}

func (s SplitSeg) matches(key string) bool {
	switch s.Kind {
	case SegWild:
		return true
	case SegField:
		return s.Key == key
	default:
		return false
	}
}

// ParseSplitPath parses a dotted --split path into a segment AST.
// Each segment is a field, *, a quoted field in brackets, a group-by list
// form, or a positional list form. List forms parse here and are rejected
// in Unpack before planning.
func ParseSplitPath(path string) ([]SplitSeg, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	var segs []SplitSeg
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

func parseSplitToken(path, rest string, needSeg bool) (*SplitSeg, string, bool, error) {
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
		seg := SplitSeg{Kind: SegWild}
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
	seg := SplitSeg{Kind: SegField, Key: key}
	return &seg, rest[end:], false, nil
}

func parseBracketSeg(path, rest string) (SplitSeg, string, error) {
	inner := rest[1:]
	if inner == "" {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if inner[0] == ']' {
		return SplitSeg{Kind: SegPositional}, inner[1:], nil
	}
	if inner[0] == '"' || inner[0] == '\'' {
		return parseQuotedField(path, inner)
	}
	end := strings.IndexByte(inner, ']')
	if end < 0 {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := inner[:end]
	if key == "" {
		return SplitSeg{Kind: SegPositional}, inner[end+1:], nil
	}
	return SplitSeg{Kind: SegGroupBy, Key: key}, inner[end+1:], nil
}

func parseQuotedField(path, quoted string) (SplitSeg, string, error) {
	quote := quoted[0]
	end := strings.IndexByte(quoted[1:], quote)
	if end < 0 {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := quoted[1 : 1+end]
	after := quoted[1+end+1:]
	if !strings.HasPrefix(after, "]") {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return SplitSeg{Kind: SegField, Key: key}, after[1:], nil
}

func splitPathMatches(path []string, spec []SplitSeg) bool {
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

func splitPathHasPrefix(path []string, spec []SplitSeg) bool {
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
