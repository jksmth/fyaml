package fyaml

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

func extractBlockReason(key, val *yaml.Node) (UnpackReason, string) {
	if !isStringKey(key) {
		return UnpackReasonNonStringKey, "non-string key"
	}
	if reason, msg := unsafeNameReason(key.Value); reason != "" {
		return reason, msg
	}
	if nodeHasComment(key) || nodeHasComment(val) {
		return UnpackReasonComment, "has a comment that a folder can't hold"
	}
	if reason, msg := derivedKeyStay(key); reason != "" {
		return reason, msg
	}
	switch val.Kind {
	case yaml.AliasNode:
		return UnpackReasonAlias, "alias"
	case yaml.SequenceNode:
		return UnpackReasonList, "list"
	case yaml.ScalarNode:
		return UnpackReasonScalar, "scalar"
	}
	if val.Anchor != "" {
		return UnpackReasonAnchor, "anchor on value"
	}
	return "", ""
}

func fileMapStayReason(val *yaml.Node) (UnpackReason, string) {
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if len(val.Content) == 0 {
		return UnpackReasonEmptyMap, "empty map"
	}
	if val.Style&yaml.FlowStyle != 0 {
		return UnpackReasonValueStyle, "flow style can't be kept in a file"
	}
	if mapHasExplicitTag(val) && (val.Tag == "!!map" || val.Tag == "") {
		return UnpackReasonValueStyle, "a !!map tag can't be kept in a file"
	}
	return "", ""
}

func folderMapStayReason(val *yaml.Node) (UnpackReason, string) {
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if val.Style&yaml.FlowStyle != 0 {
		return UnpackReasonValueStyle, "flow style can't be kept in a folder"
	}
	if mapHasExplicitTag(val) {
		return UnpackReasonValueStyle, "its tag can't be kept in a folder"
	}
	return "", ""
}

func mapHasExplicitTag(n *yaml.Node) bool {
	return n != nil && n.Style&yaml.TaggedStyle != 0
}

var yaml11Base60Key = regexp.MustCompile(`^[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+(?:\.[0-9_]*)?$`)

func yaml11BoolKey(s string) bool {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON",
		"n", "N", "no", "No", "NO", "off", "Off", "OFF":
		return true
	}
	return false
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

func derivedKeyStay(key *yaml.Node) (UnpackReason, string) {
	if !derivedKeyChanges(key) {
		return "", ""
	}
	if key.Tag == "!!str" {
		return UnpackReasonKeyStyle, "its tag can't be kept in a file name"
	}
	switch key.Style {
	case yaml.DoubleQuotedStyle, yaml.SingleQuotedStyle, yaml.LiteralStyle, yaml.FoldedStyle, yaml.TaggedStyle:
		return UnpackReasonKeyStyle, "its quoting can't be kept in a file name"
	}
	return UnpackReasonKeyStyle, "a file name would quote this key"
}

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
	derived := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key.Value}
	if yaml11BoolKey(key.Value) || yaml11Base60Key.MatchString(key.Value) || strings.Contains(key.Value, "\n") {
		derived.Style = yaml.SingleQuotedStyle
		if strings.Contains(key.Value, "\n") {
			derived.Style = yaml.DoubleQuotedStyle
		}
	}
	return derived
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
func joinPath(path string, key *yaml.Node) string {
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
// of its own. The YAML parser drops one of two trailing comments when they share
// an indentation, which they do in a file but not under the parent key.
func losesComment(m *yaml.Node) (bool, error) {
	body, err := dumpPreserve(m)
	if err != nil {
		return false, err
	}
	packed, err := redump(body)
	if err != nil {
		// The file uses an anchor from another file, so it can't be read alone.
		// The self-check still catches a lost comment.
		return false, nil
	}
	return !sameLines(body, packed), nil
}

func nodeHasComment(n *yaml.Node) bool {
	return n != nil && (n.HeadComment != "" || n.LineComment != "" || n.FootComment != "")
}

func nodeHasInclude(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if n.Tag == "!include" || n.Tag == "!include-text" {
		return true
	}
	if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, "<<include(") {
		return true
	}
	for _, c := range n.Content {
		if nodeHasInclude(c) {
			return true
		}
	}
	if n.Alias != nil && nodeHasInclude(n.Alias) {
		return true
	}
	return false
}
