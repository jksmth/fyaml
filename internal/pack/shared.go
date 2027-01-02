package pack

import (
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

func isMergeKey(n *yaml.Node) bool { return filetree.IsMergeKey(n) }

func scalarValue(n *yaml.Node) (any, error) { return filetree.ScalarValue(n) }

func stringStyle(s string, opts *Options) yaml.Style { return filetree.StringStyle(s, opts) }

func mergeTag(dst, src *yaml.Node, opts *Options) { filetree.MergeTag(dst, src, opts) }

func customTag(n *yaml.Node) string { return filetree.CustomTag(n) }

func warnReplacedTag(dst, src *yaml.Node, opts *Options) { filetree.WarnReplacedTag(dst, src, opts) }

func resolveNode(n *yaml.Node, origins *filetree.TagOrigins) (*yaml.Node, error) {
	return filetree.ResolveNode(n, origins)
}

func decodeYAMLBytes(data []byte, filename, rel string, opts *Options, loaderOpts []yaml.Option, log logger.Logger, warn, debugYAML11 bool) ([]*yaml.Node, error) {
	return filetree.DecodeYAMLBytes(data, filename, rel, opts, loaderOpts, log, warn, debugYAML11)
}

func rejectDuplicateKeys(n *yaml.Node, filePath, anchorPath string) error {
	return filetree.RejectDuplicateKeys(n, filePath, anchorPath)
}
func recordTags(n *yaml.Node, file string, opts *Options) error {
	return filetree.RecordTags(n, file, opts)
}
func documentVersions(data []byte) []string           { return filetree.DocumentVersions(data) }
func documentVersion(versions []string, i int) string { return filetree.DocumentVersion(versions, i) }
func applyYAMLVersion(n *yaml.Node, file, fileVersion string, opts *Options, warn bool) {
	filetree.ApplyYAMLVersion(n, file, fileVersion, opts, warn)
}

func convertYAML11Booleans(n *yaml.Node, file string, opts *Options, warn bool) {
	filetree.ConvertYAML11Booleans(n, file, opts, warn)
}

func DecodeDocuments(data []byte, filename, yamlVersion string, log logger.Logger) ([]*yaml.Node, error) {
	return filetree.DecodeDocuments(data, filename, yamlVersion, log)
}

func EncodeYAML(node *yaml.Node, opts *Options) ([]byte, error) {
	return filetree.EncodeYAML(node, opts)
}

func EncodeJSON(node *yaml.Node, opts *Options) ([]byte, error) {
	return filetree.EncodeJSON(node, opts)
}

func DuplicateKey(n *yaml.Node) (key, first *yaml.Node) { return filetree.DuplicateKey(n) }

func CheckPackedYAML(data []byte) error { return filetree.CheckPackedYAML(data) }

type ReservedTagError = filetree.ReservedTagError
type JSONValueError = filetree.JSONValueError
type JSONKeyError = filetree.JSONKeyError
