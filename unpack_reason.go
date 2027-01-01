package fyaml

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

func extractBlockReason(key, val *yaml.Node, lowerNames map[string]string) (UnpackReason, string) {
	if key.Kind != yaml.ScalarNode || !isStringKey(key) {
		return UnpackReasonNonStringKey, string(UnpackReasonNonStringKey)
	}
	if reason, msg := unsafeNameReason(key.Value); reason != "" {
		return reason, msg
	}
	if nodeHasComment(key) || nodeHasComment(val) {
		return UnpackReasonComment, string(UnpackReasonComment)
	}
	if reason := derivedKeyReason(key); reason != "" {
		return reason, string(reason)
	}
	if val.Kind == yaml.AliasNode {
		return UnpackReasonAlias, string(UnpackReasonAlias)
	}
	if val.Kind != yaml.MappingNode {
		if val.Kind == yaml.SequenceNode {
			return UnpackReasonList, string(UnpackReasonList)
		}
		return UnpackReasonScalar, string(UnpackReasonScalar)
	}
	if val.Anchor != "" {
		return UnpackReasonAnchor, string(UnpackReasonAnchor)
	}
	return collisionReason(key.Value, lowerNames)
}

func collisionReason(name string, lowerNames map[string]string) (UnpackReason, string) {
	if lowerNames == nil {
		return "", ""
	}
	prev, ok := lowerNames[strings.ToLower(name)]
	if !ok {
		return "", ""
	}
	if prev != name {
		msg := fmt.Sprintf("case-insensitive collision with %s", prev)
		return UnpackReasonCaseCollision, msg
	}
	return UnpackReasonDuplicateKey, string(UnpackReasonDuplicateKey)
}

func fileMapStayReason(val *yaml.Node) (UnpackReason, string) {
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if len(val.Content) == 0 {
		return UnpackReasonEmptyMap, string(UnpackReasonEmptyMap)
	}
	if val.Style&yaml.FlowStyle != 0 {
		return UnpackReasonFlowFile, string(UnpackReasonFlowFile)
	}
	if mapHasExplicitTag(val) && (val.Tag == "!!map" || val.Tag == "") {
		return UnpackReasonMapTagFile, string(UnpackReasonMapTagFile)
	}
	return "", ""
}

func folderMapStayReason(val *yaml.Node) (UnpackReason, string) {
	if val == nil || val.Kind != yaml.MappingNode {
		return "", ""
	}
	if val.Style&yaml.FlowStyle != 0 {
		return UnpackReasonFlowFolder, string(UnpackReasonFlowFolder)
	}
	if mapHasExplicitTag(val) {
		return UnpackReasonTagFolder, string(UnpackReasonTagFolder)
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

func caseCollisions(m *yaml.Node) map[string]bool {
	groups := map[string][]string{}
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		val := m.Content[i+1]
		if reason, _ := extractBlockReason(key, val, nil); reason != "" {
			continue
		}
		lower := strings.ToLower(key.Value)
		groups[lower] = append(groups[lower], key.Value)
	}
	out := map[string]bool{}
	for lower, names := range groups {
		seen := map[string]bool{}
		for _, n := range names {
			seen[n] = true
		}
		if len(seen) > 1 {
			out[lower] = true
		}
	}
	return out
}

func derivedKeyReason(key *yaml.Node) UnpackReason {
	if !derivedKeyChanges(key) {
		return ""
	}
	if key.Tag == "!!str" {
		return UnpackReasonKeyTag
	}
	switch key.Style {
	case yaml.DoubleQuotedStyle, yaml.SingleQuotedStyle, yaml.LiteralStyle, yaml.FoldedStyle, yaml.TaggedStyle:
		return UnpackReasonKeyQuoting
	}
	return UnpackReasonFileNameQuote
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

func unsafeNameReason(name string) (UnpackReason, string) {
	if name == "" {
		return UnpackReasonEmptyKey, string(UnpackReasonEmptyKey)
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return UnpackReasonUnsafeName, string(UnpackReasonUnsafeName)
	}
	if strings.HasPrefix(name, "@") || strings.HasPrefix(name, ".") {
		return UnpackReasonUnsafeName, string(UnpackReasonUnsafeName)
	}
	for _, r := range name {
		if r == 0 || unicode.IsControl(r) {
			return UnpackReasonUnsafeName, string(UnpackReasonUnsafeName)
		}
	}
	return "", ""
}

func keyDisplay(key *yaml.Node) string {
	if key.Kind != yaml.ScalarNode {
		return fmt.Sprintf("%v", key.Kind)
	}
	if strings.Contains(key.Value, ".") {
		return fmt.Sprintf("%q", key.Value)
	}
	return key.Value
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
