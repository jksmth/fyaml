package unpack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/pack"
	"go.yaml.in/yaml/v4"
	"os"
	"path/filepath"
	"strings"
)

// afterTempWrite is a test seam. When set, it runs after the planned
// tree is written to the self-check temporary directory.
var afterTempWrite func(tempDir string)

// Options configures how a YAML file is split into a folder tree.
// Unset fields use the documented defaults.
//
// List splitting will be added later. Paths such as groups[name],
// rules[labels.severity] and items[] already parse, and Unpack rejects them
// until that support lands.
type Options struct {
	// File is the YAML file to unpack (required).
	File string

	// Dir is the destination directory (required).
	Dir string

	// Split lists dotted paths to split. Empty means each top-level map is
	// split one level. Each path segment is an exact key or *, which matches
	// exactly one level. Quote a key that is empty or contains `.`, `[`, `]`,
	// `*` or a quote: config["app.yaml"].
	Split []string

	// DryRun plans the tree, runs the same destination checks as a write, and
	// runs the self-check without writing Dir.
	DryRun bool

	// YAMLVersion selects YAML 1.1 or 1.2 scalar rules, with the same type and
	// semantics as PackOptions.YAMLVersion. Empty means auto.
	YAMLVersion string

	// Logger is an optional logger for warnings and verbose output. If nil, no logging
	// is performed.
	Logger logger.Logger
}

// SplitKind is the kind of value a split extracted.
type SplitKind string

const (
	// SplitMap is a map split. List splits will add another kind later.
	SplitMap SplitKind = "map"
)

// Split is one map that Unpack split into files or folders.
type Split struct {
	// Path is the split map, in --split syntax. It is empty for the top-level map.
	Path string
	// Files are the files or folders written for this split, relative to Dir,
	// using forward slashes on every OS. A folder path ends with /.
	Files []string
	// Kind is the split kind. Today the only value is SplitMap.
	Kind SplitKind
}

// Reason is a stable machine code for why an entry stayed in its parent
// @ file. The human wording lives in Kept.Message and may change.
// New reasons may be added in minor releases, for example when list splitting
// arrives. Callers should handle unknown values.
type Reason string

const (
	// ReasonNotSelected means the entry was outside the --split paths.
	ReasonNotSelected Reason = "not-selected"
	// ReasonScalar means the value is a scalar.
	ReasonScalar Reason = "scalar"
	// ReasonList means the value is a list.
	ReasonList Reason = "list"
	// ReasonAlias means the value is an alias.
	ReasonAlias Reason = "alias"
	// ReasonNoMapChildren means the value is a map that has no map children,
	// so a folder would hold nothing but its parent @ file.
	ReasonNoMapChildren Reason = "no-map-children"
	// ReasonNotExtracted means a map stayed whole in its parent @ file
	// because none of its children could be split.
	ReasonNotExtracted Reason = "not-extracted"
	// ReasonEmptyMap means an empty map stayed because a packed file
	// or folder cannot hold one.
	ReasonEmptyMap Reason = "empty-map"
	// ReasonNonStringKey means the key is not a string, and a file or
	// folder name always packs as one.
	ReasonNonStringKey Reason = "non-string-key"
	// ReasonUnsafeName means the key is empty or cannot be a file or
	// folder name.
	ReasonUnsafeName Reason = "unsafe-name"
	// ReasonNameCollision means the key and a sibling would use the same
	// file or folder name, for example because they differ only in case.
	ReasonNameCollision Reason = "name-collision"
	// ReasonComment means a comment on the key or value, or inside it, would
	// be lost in a file or folder.
	ReasonComment Reason = "comment"
	// ReasonAnchor means the value carries an anchor that a file or
	// folder would drop.
	ReasonAnchor Reason = "anchor"
	// ReasonAliasOrder means a file or folder would pack an alias before
	// the anchor it uses.
	ReasonAliasOrder Reason = "alias-order"
	// ReasonKeyStyle means the key's quoting, tag, or a file-name quote
	// would change when packed back from a file name.
	ReasonKeyStyle Reason = "key-style"
	// ReasonValueStyle means flow style or an explicit tag on the value
	// cannot be kept in a file or folder.
	ReasonValueStyle Reason = "value-style"
)

// Kept is one entry that stayed in a parent @ file.
// Path is a display path for the summary. It is not guaranteed to be unique:
// two keys can render to the same display path.
type Kept struct {
	// Path is --split syntax when the key is a selectable scalar. An alias key,
	// a key that is not a scalar, or a key that contains both kinds of quote
	// has no --split form, so its path is display-only.
	Path    string
	Reason  Reason
	Message string
}

// PackBack is what a caller needs to pack an unpacked tree back.
// Future list splitting may set more PackOptions fields.
type PackBack struct {
	// Options can be passed to Pack. Dir is the unpack destination.
	Dir         string
	IncludesOff bool
	YAMLVersion string
	// Flags are the equivalent fyaml pack CLI flags, without the directory.
	Flags []string
}

// Result is the outcome of Unpack. The struct fields are the stable
// contract. Tree and Summary are presentation helpers; their exact wording
// may change between releases.
//
// Slice fields are never nil. An unused list is an empty slice.
type Result struct {
	// Files are the paths Unpack wrote, or would write on a dry run.
	// Each path is relative to Dir and uses forward slashes on every OS.
	Files []string
	// Splits are the maps that were split, starting with the top-level map.
	Splits []Split
	// Kept lists every key left in a parent @ file, at the top level and at every
	// opened nested level.
	Kept []Kept
	// Reordered are the paths of the maps whose keys will pack in file name order.
	// The top-level map is an empty path.
	Reordered []string
	// PackBack is what is needed to pack the tree back.
	PackBack PackBack
	// EmptyRoot is true when the input was an empty map and Unpack wrote a
	// single @ file.
	EmptyRoot bool
}

// Tree returns the planned directory tree printed by --dry-run.
// The exact wording may change between releases.
func (r *Result) Tree() string {
	if r == nil {
		return ""
	}
	return formatTree(r.PackBack.Dir, r.Files)
}

// Summary returns the CLI summary rendered from the result fields.
// The exact wording may change between releases.
func (r *Result) Summary() string {
	if r == nil {
		return ""
	}
	return formatSummary(r)
}

// unpackError matches sentinel with errors.Is while showing only msg. cause is
// the underlying error, if there is one.
type unpackError struct {
	sentinel error
	cause    error
	msg      string
}

func (e unpackError) Error() string { return e.msg }

func (e unpackError) Unwrap() []error {
	if e.cause == nil {
		return []error{e.sentinel}
	}
	return []error{e.sentinel, e.cause}
}

func unpackFail(sentinel error, msg string) error {
	return unpackError{sentinel: sentinel, msg: msg}
}

// Unpack splits a YAML file into a folder tree that pack can render back.
//
// Unpack is best effort and always verified. It splits map values, leaves
// scalars, lists, anchored maps, unsafe names and commented keys in the parent
// @ file, then packs the planned tree and the input in preserve mode and in
// canonical mode and compares them. If they differ, Unpack writes nothing and
// returns ErrUnpackSelfCheck.
//
// Options.File and Options.Dir are required. Dir must be a new or
// empty folder. An empty Split splits each top-level map one level. DryRun
// runs the same destination checks as a write and skips writing.
func Unpack(ctx context.Context, opts Options) (*Result, error) {
	opts, log, err := prepareUnpack(ctx, opts)
	if err != nil {
		return nil, err
	}
	data, ext, err := readUnpackInput(opts.File)
	if err != nil {
		return nil, err
	}
	root, err := loadUnpackDocument(data, opts.File, opts.YAMLVersion, log)
	if err != nil {
		return nil, err
	}
	if err := checkUnpackTopLevel(root, opts.File); err != nil {
		return nil, err
	}
	specs, originals, err := parseUnpackSplits(opts.Split)
	if err != nil {
		return nil, err
	}
	plan, err := retryAliasOrder(root, ext, specs, originals, log)
	if err != nil {
		return nil, err
	}
	return finishUnpack(ctx, opts, ext, data, plan, log)
}

// prepareUnpack checks the request and fills defaults. It does not read the file.
func prepareUnpack(ctx context.Context, opts Options) (Options, logger.Logger, error) {
	if err := ctx.Err(); err != nil {
		return opts, nil, fmt.Errorf("context canceled: %w", err)
	}
	if opts.File == "" {
		return opts, nil, fmt.Errorf("%w", ErrFileRequired)
	}
	if opts.Dir == "" {
		return opts, nil, fmt.Errorf("%w", ErrDirectoryRequired)
	}
	if opts.YAMLVersion == "" {
		opts.YAMLVersion = "auto"
	}
	if err := validateYAMLVersion(opts.YAMLVersion); err != nil {
		return opts, nil, err
	}
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}
	return opts, log, nil
}

// readUnpackInput reads the YAML file, normalises newlines, and rejects empty input.
func readUnpackInput(file string) ([]byte, string, error) {
	ext, err := unpackExt(file)
	if err != nil {
		return nil, "", err
	}
	// #nosec G304 -- user-controlled input path is expected for unpack
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read %s: %w", file, err)
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte{'\r'}, []byte{'\n'})
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, "", unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: it is empty", file))
	}
	return data, ext, nil
}

func parseUnpackSplits(paths []string) ([][]SplitSeg, []string, error) {
	specs, originals, err := parseSplitList(paths)
	if err != nil {
		return nil, nil, err
	}
	if err := rejectListSplits(specs, originals); err != nil {
		return nil, nil, err
	}
	return specs, originals, nil
}

func finishUnpack(ctx context.Context, opts Options, ext string, data []byte, plan *unpackPlan, log logger.Logger) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if err := checkDest(opts.Dir); err != nil {
		return nil, err
	}
	rendered, err := renderPlan(plan)
	if err != nil {
		return nil, err
	}
	if err := selfCheckUnpack(ctx, ext, data, rendered, plan, opts); err != nil {
		return nil, err
	}
	result := buildResult(plan, rendered, opts)
	return writeUnpackResult(opts, rendered, result, log)
}

// writeUnpackResult returns the dry-run result, or writes the rendered tree.
func writeUnpackResult(opts Options, rendered map[string][]byte, result *Result, log logger.Logger) (*Result, error) {
	if opts.DryRun {
		log.Debugf("dry-run: planned %d files", len(result.Files))
		return result, nil
	}
	if err := WriteDest(opts.Dir, rendered); err != nil {
		return nil, err
	}
	return result, nil
}

func unpackExt(file string) (string, error) {
	// The input file may use an uppercase extension. Pack loading is
	// case-sensitive, so classify the lowercased name, then write lowercase.
	base := filepath.Base(file)
	ext := filepath.Ext(base)
	lowerExt := strings.ToLower(ext)
	classified := strings.TrimSuffix(base, ext) + lowerExt
	switch {
	case lowerExt == ".json" && filetree.IsYAMLFileName(classified):
		return "", unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("%s: JSON input is not supported (unpack reads a .yml or .yaml file)", file))
	case (lowerExt == ".yml" || lowerExt == ".yaml") && filetree.IsYAMLFileName(classified):
		return lowerExt, nil
	default:
		return "", unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("unpack input must be a .yml or .yaml file: %s", file))
	}
}

func parseSplitList(paths []string) ([][]SplitSeg, []string, error) {
	if len(paths) == 0 {
		return [][]SplitSeg{{{Kind: SegWild}}}, []string{"*"}, nil
	}
	specs := make([][]SplitSeg, 0, len(paths))
	originals := make([]string, 0, len(paths))
	for _, p := range paths {
		segs, err := ParseSplitPath(p)
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, segs)
		originals = append(originals, p)
	}
	return specs, originals, nil
}

func rejectListSplits(specs [][]SplitSeg, originals []string) error {
	for i, spec := range specs {
		for _, seg := range spec {
			if seg.Kind == SegGroupBy || seg.Kind == SegPositional {
				return fmt.Errorf("%w: %q: splitting lists is not supported yet", ErrInvalidSplitPath, originals[i])
			}
		}
	}
	return nil
}

func loadUnpackDocument(data []byte, filename string, version string, log logger.Logger) (*yaml.Node, error) {
	docs, err := decodeUnpackDocuments(data, filename, version, log)
	if err != nil {
		return nil, err
	}
	root, err := oneUnpackDocument(docs, filename)
	if err != nil {
		return nil, err
	}
	if err := rejectUnpackDuplicateKeys(root, filename); err != nil {
		return nil, err
	}
	return root, nil
}

func decodeUnpackDocuments(data []byte, filename string, version string, log logger.Logger) ([]*yaml.Node, error) {
	docs, err := pack.DecodeDocuments(data, filename, version, log)
	if err != nil {
		var reserved *pack.ReservedTagError
		if errors.As(err, &reserved) {
			return nil, unpackError{sentinel: ErrUnpackUnsupportedInput, cause: err, msg: reserved.Error()}
		}
		return nil, unpackError{sentinel: ErrUnpackInvalidYAML, cause: err, msg: err.Error()}
	}
	return docs, nil
}

func oneUnpackDocument(docs []*yaml.Node, filename string) (*yaml.Node, error) {
	// readUnpackInput already rejects blank files. Decode can still return
	// no documents, so this empty check stays.
	if len(docs) == 0 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: it is empty", filename))
	}
	if len(docs) > 1 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("multi-document input is not supported: %s", filename))
	}
	return docs[0], nil
}

func rejectUnpackDuplicateKeys(root *yaml.Node, filename string) error {
	if key, first := pack.DuplicateKey(root); key != nil {
		return unpackFail(ErrUnpackInvalidYAML, fmt.Sprintf("cannot unpack %s: line %d:%d: mapping key %q already defined at line %d", filename, key.Line, key.Column, key.Value, first.Line))
	}
	return nil
}

func checkUnpackTopLevel(root *yaml.Node, filename string) error {
	if root.Kind == yaml.MappingNode {
		return nil
	}
	kind := "a scalar"
	if root.Kind == yaml.SequenceNode {
		kind = "a list"
	}
	return unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: the top level is %s, and fyaml folders need a map at the top", filename, kind))
}

// SetAfterTempWrite sets the self-check test hook.
func SetAfterTempWrite(fn func(tempDir string)) { afterTempWrite = fn }

// Sentinel errors for unpack. The root package maps these to its public sentinels.
var (
	ErrFileRequired           = errors.New("file is required")
	ErrDirectoryRequired      = errors.New("directory is required")
	ErrDestinationNotEmpty    = errors.New("destination is not empty")
	ErrDestinationSymlink     = errors.New("destination is a symlink")
	ErrDestinationNotDir      = errors.New("destination is not a directory")
	ErrUnpackInvalidYAML      = errors.New("invalid YAML input")
	ErrUnpackUnsupportedInput = errors.New("unsupported unpack input")
	ErrInvalidSplitPath       = errors.New("invalid split path")
	ErrSplitPathUnmatched     = errors.New("split path matched no key")
	ErrUnpackSelfCheck        = errors.New("unpack self-check failed")
	ErrInvalidYAMLVersion     = errors.New("invalid YAML version")
)

func validateYAMLVersion(v string) error {
	switch v {
	case "", "auto", "1.1", "1.2":
		return nil
	default:
		return fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, v)
	}
}
