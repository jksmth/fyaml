package fyaml

import (
	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/unpack"
)

type splitSeg = unpack.SplitSeg

const (
	segField      = unpack.SegField
	segWild       = unpack.SegWild
	segGroupBy    = unpack.SegGroupBy
	segPositional = unpack.SegPositional
)

func parseSplitPath(path string) ([]splitSeg, error) {
	segs, err := unpack.ParseSplitPath(path)
	return segs, mapUnpackError(err)
}

func joinPath(path string, key *yaml.Node) string { return unpack.JoinPath(path, key) }

func unsafeNameReason(name string) (UnpackReason, string) {
	reason, msg := unpack.UnsafeNameReason(name)
	return UnpackReason(reason), msg
}

func writeUnpackTree(dir string, files map[string][]byte) error {
	return unpack.WriteDest(dir, files)
}
