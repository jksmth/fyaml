package filetree

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	yamlVersionAuto = "auto"
	yamlVersion11   = "1.1"
	yamlVersion12   = "1.2"
)

// yaml11Base60Int matches YAML 1.1 base-60 integers such as 1:20 and 12:30:45.
var yaml11Base60Int = regexp.MustCompile(`^[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+$`)

// yaml11Base60Float matches YAML 1.1 base-60 floats such as 1:20.5.
var yaml11Base60Float = regexp.MustCompile(`^[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*$`)

// yaml11SpacedTimestamp matches YAML 1.1 timestamps that use a space instead of T.
// go-yaml already resolves the ISO forms, including date-only values.
var yaml11SpacedTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2} [0-9]{1,2}:[0-9]{2}:[0-9]{2}(\.[0-9]*)?([ \t]*(Z|[-+][0-9]{1,2}(:[0-9]{2})?))?$`)

var yamlDirectiveLine = regexp.MustCompile("^(?:\uFEFF)?%YAML[ \t]+(1\\.[0-9]{1,2})[ \t]*(?:#.*)?$")

func (o *Options) yamlVersion() string {
	if o == nil || o.YAMLVersion == "" {
		return yamlVersionAuto
	}
	return o.YAMLVersion
}

// honorYAML11 reports whether a document declaring fileVersion is read as YAML 1.1.
func (o *Options) honorYAML11(fileVersion string) bool {
	switch o.yamlVersion() {
	case yamlVersion11:
		return true
	case yamlVersion12:
		return false
	default:
		return fileVersion == yamlVersion11
	}
}

// documentVersions returns the %YAML version declared for each document in data.
// A document with no directive has an empty version. The slice includes empty documents.
func documentVersions(data []byte) []string {
	var versions []string
	pending := ""
	started := false
	for _, raw := range splitYAMLLines(data) {
		line := strings.TrimRight(raw, "\r")
		if m := yamlDirectiveLine.FindStringSubmatch(line); m != nil {
			pending = m[1]
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || strings.HasPrefix(trimmed, "--- ") || strings.HasPrefix(trimmed, "---\t") {
			versions = append(versions, pending)
			pending = ""
			started = true
			continue
		}
		if trimmed == "..." {
			pending = ""
			continue
		}
		if !started && trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "%") {
			versions = append(versions, pending)
			pending = ""
			started = true
		}
	}
	if !started {
		// Directives or comments only: the loader may still yield one empty document.
		versions = append(versions, pending)
	}
	return versions
}

func splitYAMLLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))), "\n")
}

// applyYAMLVersion converts YAML 1.1 booleans when this document is read as 1.1,
// and warns about 1.1 forms that are still read as strings.
func applyYAMLVersion(n *yaml.Node, file, fileVersion string, opts *Options, warn bool) {
	if n == nil || !opts.honorYAML11(fileVersion) {
		return
	}
	convertYAML11Booleans(n, file, opts, warn)
	if warn {
		warnYAML11Forms(n, file, opts)
	}
}

func convertYAML11Booleans(n *yaml.Node, file string, opts *Options, warn bool) {
	if n == nil || n.Kind == yaml.AliasNode {
		return
	}
	if n.Kind == yaml.ScalarNode {
		convertYAML11BoolScalar(n)
		return
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			if warn {
				warnYAML11BoolKey(key, file, opts)
			}
			convertYAML11Booleans(key, file, opts, warn)
			convertYAML11Booleans(n.Content[i+1], file, opts, warn)
		}
		return
	}
	for _, child := range n.Content {
		convertYAML11Booleans(child, file, opts, warn)
	}
}

func convertYAML11BoolScalar(n *yaml.Node) {
	if !yaml11BoolScalar(n) {
		return
	}
	value, _ := yaml11Bool(n.Value)
	n.Value = strconv.FormatBool(value)
	n.Tag = "!!bool"
	n.Style = 0
}

// warnYAML11BoolKey warns once for a mapping key written as a YAML 1.1 boolean.
// Aliases are not followed, and a later read of the same file and position is skipped.
func warnYAML11BoolKey(key *yaml.Node, file string, opts *Options) {
	if key == nil || key.Kind == yaml.AliasNode || !yaml11BoolScalar(key) {
		return
	}
	value, _ := yaml11Bool(key.Value)
	at := nodeAt(file, key)
	if opts != nil && !opts.noteYAML11KeyWarn(at+"\x00"+key.Value) {
		return
	}
	opts.log().Warnf("key %q at %s is read as boolean %s under YAML 1.1", key.Value, at, strconv.FormatBool(value))
}

// yaml11BoolScalar reports whether n is an unquoted YAML 1.1 boolean spelling,
// including an explicit !!bool tag. true/false are already booleans.
func yaml11BoolScalar(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode || n.Style != 0 {
		return false
	}
	tag := n.ShortTag()
	if tag != "" && tag != "!!bool" && tag != "!!str" {
		return false
	}
	_, ok := yaml11Bool(n.Value)
	return ok
}

func warnYAML11Forms(n *yaml.Node, file string, opts *Options) {
	if n == nil {
		return
	}
	if n.Kind == yaml.ScalarNode && n.Style == 0 && customTag(n) == "" {
		if reason := yaml11Unhonored(n.Value); reason != "" {
			opts.log().Warnf("%s at %s is read as a string", reason, nodeAt(file, n))
		}
	}
	for _, child := range n.Content {
		warnYAML11Forms(child, file, opts)
	}
}

// yaml11Unhonored names a YAML 1.1 form that fyaml still reads as a string.
// go-yaml already resolves 1.1 octal (0755), binary (0b1010), and underscore numbers.
func yaml11Unhonored(s string) string {
	switch {
	case yaml11Base60Int.MatchString(s) || yaml11Base60Float.MatchString(s):
		return "YAML 1.1 base-60 number " + strconv.Quote(s)
	case yaml11SpacedTimestamp.MatchString(s):
		return "YAML 1.1 timestamp " + strconv.Quote(s)
	}
	return ""
}

// documentVersion picks the version for document index i.
func documentVersion(versions []string, i int) string {
	if i >= 0 && i < len(versions) {
		return versions[i]
	}
	return ""
}
