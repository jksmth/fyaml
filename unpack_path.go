package fyaml

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// splitSeg is one segment of a --split path.
type splitSeg struct {
	wild   bool
	key    string
	quoted bool
}

func (s splitSeg) matches(key string) bool {
	if s.wild {
		return true
	}
	return s.key == key
}

func (s splitSeg) String() string {
	if s.wild {
		return "*"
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

// parseSplitPath parses a dotted --split path.
// Each segment is an exact key or *, which matches exactly one level.
// A quoted segment in brackets names a key that contains dots: config["app.yaml"].
// Bracket list forms such as groups[name], rules[labels.severity] and items[]
// are recognized and rejected: list splitting is not supported yet.
func parseSplitPath(path string) ([]splitSeg, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	var segs []splitSeg
	i := 0
	needSeg := true
	for i < len(path) {
		if path[i] == '.' {
			if needSeg {
				return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
			}
			needSeg = true
			i++
			if i == len(path) {
				return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
			}
			continue
		}
		if path[i] == '[' {
			seg, n, err := parseBracketSeg(path, i)
			if err != nil {
				return nil, err
			}
			segs = append(segs, seg)
			i = n
			needSeg = false
			continue
		}
		if !needSeg {
			return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
		}
		if path[i] == '*' {
			segs = append(segs, splitSeg{wild: true})
			i++
			needSeg = false
			continue
		}
		start := i
		for i < len(path) && path[i] != '.' && path[i] != '[' {
			i++
		}
		key := path[start:i]
		if key == "" || key == "**" {
			return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
		}
		segs = append(segs, splitSeg{key: key})
		needSeg = false
	}
	if needSeg || len(segs) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return segs, nil
}

func parseBracketSeg(path string, i int) (splitSeg, int, error) {
	// path[i] == '['
	rest := path[i+1:]
	if rest == "" {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if rest[0] == ']' {
		return splitSeg{}, 0, listSplitError(path)
	}
	if rest[0] == '"' || rest[0] == '\'' {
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
		return splitSeg{key: key, quoted: true}, consumed, nil
	}
	// Unquoted brackets are the list-splitting form.
	close := strings.IndexByte(rest, ']')
	if close < 0 {
		return splitSeg{}, 0, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	inner := rest[:close]
	if inner == "" || isListBracketInner(inner) {
		return splitSeg{}, 0, listSplitError(path)
	}
	return splitSeg{}, 0, listSplitError(path)
}

func isListBracketInner(inner string) bool {
	if inner == "" {
		return true
	}
	for _, r := range inner {
		if r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return true
	}
	_, _ = utf8.DecodeRuneInString(inner)
	return true
}

func listSplitError(path string) error {
	return fmt.Errorf("%w: %s (needs #137)", ErrListSplitUnsupported, path)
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
