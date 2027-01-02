package unpack

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/pack"
	"go.yaml.in/yaml/v4"
	"golang.org/x/text/unicode/norm"
)

func extractBlockReason(key, val *yaml.Node) (Reason, string) {
	if !isStringKey(key) {
		return ReasonNonStringKey, "non-string key"
	}
	if reason, msg := UnsafeNameReason(key.Value); reason != "" {
		return reason, msg
	}
	if nodeHasComment(key) || nodeHasComment(val) {
		return ReasonComment, "has a comment that a file or folder can't hold"
	}
	if reason, msg := derivedKeyKeep(key); reason != "" {
		return reason, msg
	}
	switch val.Kind {
	case yaml.AliasNode:
		return ReasonAlias, "alias"
	case yaml.SequenceNode:
		return ReasonList, "list"
	case yaml.ScalarNode:
		return ReasonScalar, "scalar"
	}
	if val.Anchor != "" {
		return ReasonAnchor, "anchor on value"
	}
	return "", ""
}

func fileMapKeepReason(val *yaml.Node) (Reason, string) {
	// extractBlockReason already keeps aliases, lists, and scalars. This
	// guard stays so a non-map does not look like an empty or flow map.
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if len(val.Content) == 0 {
		return ReasonEmptyMap, "empty map"
	}
	if val.Style&yaml.FlowStyle != 0 {
		return ReasonValueStyle, "flow style can't be kept in a file"
	}
	if mapHasExplicitTag(val) && (val.Tag == "!!map" || val.Tag == "") {
		return ReasonValueStyle, "a !!map tag can't be kept in a file"
	}
	return "", ""
}

func folderMapKeepReason(val *yaml.Node) (Reason, string) {
	// Same guard as fileMapKeepReason: extractBlockReason runs first, and
	// this function still refuses to treat a non-map as a folder map.
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if len(val.Content) == 0 {
		return ReasonEmptyMap, "empty map"
	}
	if val.Style&yaml.FlowStyle != 0 {
		return ReasonValueStyle, "flow style can't be kept in a folder"
	}
	if mapHasExplicitTag(val) {
		return ReasonValueStyle, "its tag can't be kept in a folder"
	}
	return "", ""
}

func mapHasExplicitTag(n *yaml.Node) bool {
	return n != nil && n.Style&yaml.TaggedStyle != 0
}

// nameCollisions groups the keys of m that could use the same file or folder
// name, by nameFold of each key. Every key in a group stays in the parent file.
func nameCollisions(m *yaml.Node, ext string) map[string][]string {
	groups := map[string][]string{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		if reason, _ := extractBlockReason(key, m.Content[i+1]); reason == "" {
			groups[nameFold(key.Value)] = append(groups[nameFold(key.Value)], key.Value)
		}
	}
	out := map[string][]string{}
	for fold, names := range groups {
		// The file for foo and the folder for foo.yml would share one path.
		group := slices.Concat(names, groups[fold+ext])
		if base, ok := strings.CutSuffix(fold, ext); ok {
			group = append(group, groups[base]...)
		}
		if len(group) > 1 {
			out[fold] = group
		}
	}
	return out
}

func collisionMessage(name, sibling string) string {
	switch {
	case nfcName(name) == nfcName(sibling):
		return "same name as a sibling after Unicode normalisation"
	case nameFold(name) == nameFold(sibling):
		return fmt.Sprintf("case-insensitive collision with %s", sibling)
	}
	return fmt.Sprintf("its file or folder name could match that of %s", sibling)
}

func derivedKeyKeep(key *yaml.Node) (Reason, string) {
	if !derivedKeyChanges(key) {
		return "", ""
	}
	if key.Tag == "!!str" {
		return ReasonKeyStyle, "its tag can't be kept in a file name"
	}
	switch key.Style {
	case yaml.DoubleQuotedStyle, yaml.SingleQuotedStyle, yaml.LiteralStyle, yaml.FoldedStyle, yaml.TaggedStyle:
		return ReasonKeyStyle, "its quoting can't be kept in a file name"
	}
	return ReasonKeyStyle, "a file name would quote this key"
}

// derivedKeyChanges reports whether packing key back from a file or folder
// name would change the key's quoting, tag, or spelling. Planning calls this
// through derivedKeyKeep before it extracts a key. A dump error counts as a
// change, so the key stays in the parent file.
func derivedKeyChanges(key *yaml.Node) bool {
	authored, err := dumpKey(key)
	if err != nil {
		return true
	}
	packed, err := dumpKey(derivedKeyNode(key))
	if err != nil {
		return true
	}
	return authored != packed
}

func derivedKeyNode(key *yaml.Node) *yaml.Node {
	return filetree.DerivedKey(key.Value, nil)
}

func dumpKey(key *yaml.Node) (string, error) {
	m := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
		Content: []*yaml.Node{
			key,
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
		},
	}
	b, err := dumpPreserve(m)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	return line, nil
}

// dumpPreserve encodes n the way pack writes a file in preserve mode.
// Planning checks and render both use this encode. It is not a render step.
func dumpPreserve(n *yaml.Node) ([]byte, error) {
	opts := &pack.Options{
		Mode:   pack.ModePreserve,
		Indent: 2,
	}
	return pack.EncodeYAML(n, opts)
}

func isStringKey(key *yaml.Node) bool {
	if key.Kind != yaml.ScalarNode {
		return false
	}
	switch key.Tag {
	case "", "!!str":
		return true
	default:
		return false
	}
}

// joinPath appends key to path in --split syntax. A name that --split would read
// as more than one plain key is quoted, for example config["app.yaml"].
func JoinPath(path string, key *yaml.Node) string {
	name := key.Value
	switch {
	case key.Kind == yaml.AliasNode:
		name = "*" + aliasName(key)
	case key.Kind != yaml.ScalarNode:
		name = "non-scalar key"
	case name == "" || strings.ContainsAny(name, `.[]*"'`):
		quote := `"`
		if strings.Contains(name, quote) {
			quote = "'"
		}
		return path + "[" + quote + name + quote + "]"
	}
	if path == "" {
		return name
	}
	return path + "." + name
}

func appendMap(m, key, val *yaml.Node) {
	m.Content = append(m.Content, key, val)
}

func copyMapMeta(dst, src *yaml.Node) {
	dst.HeadComment = src.HeadComment
	dst.LineComment = src.LineComment
	dst.FootComment = src.FootComment
	dst.Style = src.Style
	dst.Tag = src.Tag
	if dst.Tag == "" {
		dst.Tag = "!!map"
	}
}

// losesComment reports whether pack would drop a comment from m once m is a file
// of its own. The planner calls this before it extracts a file or folder.
// The YAML parser drops one of two trailing comments when they share an
// indentation, which they do in a file but not under the parent key.
// A dump error is returned. If the node cannot be read alone, because it
// uses an anchor from another file, the check reports no loss and the
// self-check still catches a lost comment.
func losesComment(m *yaml.Node) (bool, error) {
	body, err := dumpPreserve(m)
	if err != nil {
		return false, err
	}
	packed, err := redump(body)
	if err != nil {
		// The file uses an anchor from another file, so it can't be read alone.
		// The self-check still catches a lost comment. Keep this path: a
		// cross-file alias is valid unpack input.
		return false, nil
	}
	return !sameLines(body, packed), nil
}

// redump reads rendered YAML and renders it again, as a second pack would.
func redump(data []byte) ([]byte, error) {
	docs, err := pack.DecodeDocuments(data, "unpack.yml", "auto", nil)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("rendered YAML is empty")
	}
	return dumpPreserve(docs[0])
}

// sameLines reports whether a and b hold the same lines, ignoring their order,
// indentation, and blank lines.
func sameLines(a, b []byte) bool {
	return slices.Equal(sortedLines(a), sortedLines(b))
}

func sortedLines(data []byte) []string {
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	slices.Sort(out)
	return out
}

func nodeHasComment(n *yaml.Node) bool {
	return n != nil && (n.HeadComment != "" || n.LineComment != "" || n.FootComment != "")
}

func nfcName(s string) string {
	return norm.NFC.String(s)
}

func nameFold(s string) string {
	return strings.ToLower(nfcName(s))
}

func windowsReservedName(name string) bool {
	base := name
	if i := strings.IndexByte(name, '.'); i >= 0 {
		base = name[:i]
	}
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

func UnsafeNameReason(name string) (Reason, string) {
	if name == "" {
		return ReasonUnsafeName, "empty key"
	}
	// Pack skips dotfiles and treats @ names as parent files or folders.
	if filetree.IsDotName(name) || strings.HasPrefix(name, "@") {
		return ReasonUnsafeName, "unsafe file name"
	}
	// Write-safety rules: a key becomes a file or folder name on disk.
	if len(name) > 255 {
		return ReasonUnsafeName, "unsafe file name"
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return ReasonUnsafeName, "unsafe file name"
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return ReasonUnsafeName, "unsafe file name"
	}
	// Windows rejects these characters, or reads : as part of another file. They
	// work elsewhere and keys such as build:linux are common, so only Windows
	// keeps them in the parent file.
	if runtime.GOOS == "windows" && strings.ContainsAny(name, `<>:"|?*`) {
		return ReasonUnsafeName, "unsafe file name on Windows"
	}
	if windowsReservedName(name) {
		return ReasonUnsafeName, "unsafe file name"
	}
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			return ReasonUnsafeName, "unsafe file name"
		}
	}
	return "", ""
}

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
		// List forms parse and are rejected before planning. They stay for
		// later list splitting, and they never match a map key.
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
