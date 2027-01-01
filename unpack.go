package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
)

// unpackAfterTempWrite is a test seam. When set, it runs after the planned
// tree is written to the self-check temporary directory.
var unpackAfterTempWrite func(tempDir string)

// UnpackOptions configures how a YAML file is split into a folder tree.
// Unset fields use the documented defaults.
//
// List splitting will be added later. Paths such as groups[name],
// rules[labels.severity] and items[] already parse, and Unpack rejects them
// until that support lands. A future OrderPrefix mode will default to on;
// it is not an option yet.
type UnpackOptions struct {
	// File is the YAML file to unpack (required).
	File string

	// Dir is the destination directory (required).
	Dir string

	// Split lists dotted paths to split. Empty means each top-level map is
	// split one level. Each path segment is an exact key or *, which matches
	// exactly one level. Quote a key that contains dots: config["app.yaml"].
	Split []string

	// DryRun plans the tree, runs the same destination checks as a write, and
	// runs the self-check without writing Dir.
	DryRun bool

	// Force allows writing into a destination that already exists and is not empty.
	// Unpack writes only the planned files and does not delete anything already there.
	// Existing files that pack would load are included in the self-check. If they
	// change the packed result, Unpack writes nothing.
	Force bool

	// YAMLVersion selects YAML 1.1 or 1.2 scalar rules, with the same type and
	// semantics as PackOptions.YAMLVersion. Empty means YAMLVersionAuto.
	YAMLVersion YAMLVersion

	// Logger is an optional logger for warnings and verbose output. If nil, no logging
	// is performed. fyaml writes nothing to stderr itself: to collect warnings, pass a
	// Logger whose Warnf keeps them.
	Logger Logger
}

// UnpackSplitKind is the kind of value a split extracted.
type UnpackSplitKind string

const (
	// UnpackSplitMap is a map split. List splits will add another kind later.
	UnpackSplitMap UnpackSplitKind = "map"
)

// UnpackSplit is one map that Unpack split into files or folders.
type UnpackSplit struct {
	// Path is the split map, in --split syntax. It is empty for the top-level map.
	Path string
	// Files are the files or folders written for this split, relative to Dir,
	// using forward slashes on every OS. A folder path ends with /.
	Files []string
	// Kind is the split kind. Today the only value is UnpackSplitMap.
	Kind UnpackSplitKind
}

// UnpackReason is a stable machine code for why an entry stayed in its parent
// @ file. The human wording lives in UnpackKept.Message and may change.
// New reasons may be added in minor releases, for example when list splitting
// arrives. Callers should handle unknown values.
type UnpackReason string

const (
	// UnpackReasonNotSelected means the entry was outside the --split paths.
	UnpackReasonNotSelected UnpackReason = "not-selected"
	// UnpackReasonScalar means the value is a scalar.
	UnpackReasonScalar UnpackReason = "scalar"
	// UnpackReasonList means the value is a list.
	UnpackReasonList UnpackReason = "list"
	// UnpackReasonAlias means the value is an alias.
	UnpackReasonAlias UnpackReason = "alias"
	// UnpackReasonNoMapChildren means the value is a map that has no map children,
	// so a folder would hold nothing but its parent @ file.
	UnpackReasonNoMapChildren UnpackReason = "no-map-children"
	// UnpackReasonEmptyMap means an empty map stayed because a packed file
	// cannot hold one.
	UnpackReasonEmptyMap UnpackReason = "empty-map"
	// UnpackReasonNonStringKey means the key is not a string, and a file or
	// folder name always packs as one.
	UnpackReasonNonStringKey UnpackReason = "non-string-key"
	// UnpackReasonUnsafeName means the key is empty or cannot be a file or
	// folder name.
	UnpackReasonUnsafeName UnpackReason = "unsafe-name"
	// UnpackReasonNameCollision means the key and a sibling would use the same
	// file or folder name, for example because they differ only in case.
	UnpackReasonNameCollision UnpackReason = "name-collision"
	// UnpackReasonComment means a comment on the key or value, or inside it, would
	// be lost in a file or folder.
	UnpackReasonComment UnpackReason = "comment"
	// UnpackReasonAnchor means the value carries an anchor that a file or
	// folder would drop.
	UnpackReasonAnchor UnpackReason = "anchor"
	// UnpackReasonAliasOrder means a file or folder would pack an alias before
	// the anchor it uses.
	UnpackReasonAliasOrder UnpackReason = "alias-order"
	// UnpackReasonKeyStyle means the key's quoting, tag, or a file-name quote
	// would change when packed back from a file name.
	UnpackReasonKeyStyle UnpackReason = "key-style"
	// UnpackReasonValueStyle means flow style or an explicit tag on the value
	// cannot be kept in a file or folder.
	UnpackReasonValueStyle UnpackReason = "value-style"
)

// UnpackKept is one entry that stayed in a parent @ file.
// Path is a display path for the summary. It is not guaranteed to be unique:
// two keys can render to the same display path.
type UnpackKept struct {
	// Path is the entry, in --split syntax. An alias key or a key that is not a
	// scalar has no --split form, so its path is only a description.
	Path    string
	Reason  UnpackReason
	Message string
}

// UnpackPackBack is what a caller needs to pack an unpacked tree back.
// Future list splitting may set more PackOptions fields.
type UnpackPackBack struct {
	// Options can be passed to Pack. Dir is the unpack destination.
	Options PackOptions
	// Flags are the equivalent fyaml pack CLI flags, without the directory.
	Flags []string
}

// UnpackResult is the outcome of Unpack. The struct fields are the stable
// contract. Tree and Summary are presentation helpers; their exact wording
// may change between releases.
//
// Slice fields are never nil. An unused list is an empty slice.
type UnpackResult struct {
	// Files are the paths Unpack wrote, or would write on a dry run.
	// Each path is relative to Dir and uses forward slashes on every OS.
	Files []string
	// Splits are the maps that were split, starting with the top-level map.
	Splits []UnpackSplit
	// Kept lists every key left in a parent @ file, at the top level and at every
	// opened nested level.
	Kept []UnpackKept
	// Reordered are the paths of the maps whose keys will pack in file name order.
	// The top-level map is an empty path.
	Reordered []string
	// PackBack is what is needed to pack the tree back.
	PackBack UnpackPackBack
	// Overwritten are existing destination files that Force replaced.
	Overwritten []string
	// LeftInPlace are existing destination files that Force left untouched.
	// Each path is relative to Dir and uses forward slashes on every OS.
	LeftInPlace []string

	emptyRoot bool
}

// Tree returns the planned directory tree printed by --dry-run.
// The exact wording may change between releases.
func (r *UnpackResult) Tree() string {
	if r == nil {
		return ""
	}
	return formatUnpackTree(r.PackBack.Options.Dir, r.Files)
}

// Summary returns the CLI summary rendered from the result fields.
// The exact wording may change between releases.
func (r *UnpackResult) Summary() string {
	if r == nil {
		return ""
	}
	return formatUnpackSummary(r)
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
// @ file, then packs the planned tree in preserve mode and compares it with
// fyaml's preserve-mode rendering of the input. If they differ, Unpack writes
// nothing and returns ErrUnpackSelfCheck.
//
// UnpackOptions.File and UnpackOptions.Dir are required. An empty Split splits
// each top-level map one level. DryRun skips writing. Force allows a non-empty
// destination: Unpack writes the planned files and leaves every other existing
// file in place.
func Unpack(ctx context.Context, opts UnpackOptions) (*UnpackResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if opts.File == "" {
		return nil, fmt.Errorf("%w", ErrFileRequired)
	}
	if opts.Dir == "" {
		return nil, fmt.Errorf("%w", ErrDirectoryRequired)
	}
	if opts.YAMLVersion == "" {
		opts.YAMLVersion = YAMLVersionAuto
	}
	if opts.YAMLVersion != YAMLVersionAuto && opts.YAMLVersion != YAMLVersion11 && opts.YAMLVersion != YAMLVersion12 {
		return nil, fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, opts.YAMLVersion)
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	ext, err := unpackExt(opts.File)
	if err != nil {
		return nil, err
	}

	// #nosec G304 -- user-controlled input path is expected for unpack
	data, err := os.ReadFile(opts.File)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", opts.File, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: it is empty", opts.File))
	}

	root, err := loadUnpackDocument(data, opts.File, opts.YAMLVersion, log)
	if err != nil {
		return nil, err
	}
	if err := checkUnpackTopLevel(root, opts.File); err != nil {
		return nil, err
	}

	specs, originals, err := parseSplitList(opts.Split)
	if err != nil {
		return nil, err
	}
	if err := rejectListSplits(specs, originals); err != nil {
		return nil, err
	}

	plan, err := planUnpack(root, ext, specs, originals, log)
	if err != nil {
		return nil, err
	}

	return finishUnpack(ctx, opts, ext, data, plan, log)
}

func finishUnpack(ctx context.Context, opts UnpackOptions, ext string, data []byte, plan *unpackPlan, log Logger) (*UnpackResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if err := checkDest(opts.Dir, opts.Force); err != nil {
		return nil, err
	}
	rendered, err := renderPlan(plan)
	if err != nil {
		return nil, err
	}
	if err := checkPlannedDirs(opts.Dir, rendered); err != nil {
		return nil, err
	}
	if err := checkDestSymlinks(opts.Dir, rendered); err != nil {
		return nil, err
	}
	leftovers, err := selfCheckUnpack(ctx, ext, data, rendered, plan, opts)
	if err != nil {
		return nil, err
	}
	result := buildUnpackResult(plan, rendered, opts)
	result.LeftInPlace = leftovers
	if result.LeftInPlace == nil {
		result.LeftInPlace = []string{}
	}
	if opts.DryRun {
		log.Debugf("dry-run: planned %d files", len(result.Files))
		return result, nil
	}
	overwritten, err := writeUnpackTree(opts.Dir, rendered, opts.Force)
	if err != nil {
		return nil, err
	}
	result.Overwritten = overwritten
	if result.Overwritten == nil {
		result.Overwritten = []string{}
	}
	return result, nil
}

func unpackExt(file string) (string, error) {
	ext := filepath.Ext(file)
	switch strings.ToLower(ext) {
	case ".yml":
		return ".yml", nil
	case ".yaml":
		return ".yaml", nil
	case ".json":
		return "", unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("%s: JSON input is not supported (unpack reads a .yml or .yaml file)", file))
	default:
		return "", unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("unpack input must be a .yml or .yaml file: %s", file))
	}
}

func parseSplitList(paths []string) ([][]splitSeg, []string, error) {
	if len(paths) == 0 {
		return [][]splitSeg{{{kind: segWild}}}, []string{"*"}, nil
	}
	specs := make([][]splitSeg, 0, len(paths))
	originals := make([]string, 0, len(paths))
	for _, p := range paths {
		segs, err := parseSplitPath(p)
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, segs)
		originals = append(originals, p)
	}
	return specs, originals, nil
}

func rejectListSplits(specs [][]splitSeg, originals []string) error {
	for i, spec := range specs {
		for _, seg := range spec {
			if seg.kind == segGroupBy || seg.kind == segPositional {
				return fmt.Errorf("%w: %q: splitting lists is not supported yet", ErrInvalidSplitPath, originals[i])
			}
		}
	}
	return nil
}

func loadUnpackDocument(data []byte, filename string, version YAMLVersion, log Logger) (*yaml.Node, error) {
	docs, err := filetree.DecodeDocuments(data, filename, string(version), log)
	if err != nil {
		return nil, unpackError{sentinel: ErrUnpackInvalidYAML, cause: err, msg: fmt.Sprintf("failed to parse %s: %v", filename, err)}
	}
	if len(docs) == 0 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: it is empty", filename))
	}
	if len(docs) > 1 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("multi-document input is not supported: %s", filename))
	}
	if key, first := filetree.DuplicateKey(docs[0]); key != nil {
		return nil, unpackFail(ErrUnpackInvalidYAML, fmt.Sprintf("cannot unpack %s: line %d:%d: mapping key %q already defined at line %d", filename, key.Line, key.Column, key.Value, first.Line))
	}
	return docs[0], nil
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

func checkPlannedDirs(dir string, files map[string][]byte) error {
	for _, rel := range sortedKeys(files) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("cannot write %s: %s is a symlink", rel, rel)
		}
		if info.IsDir() {
			return fmt.Errorf("cannot write %s: a directory with that name already exists in %s", rel, dir)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot write %s: %s is not a regular file", rel, rel)
		}
	}
	return nil
}

func checkDest(dir string, force bool) error {
	// Clean drops a trailing slash, which would make Lstat follow a symlink.
	info, err := os.Lstat(filepath.Clean(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat destination %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("destination %s is a symlink", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read destination %s: %w", dir, err)
	}
	if len(entries) > 0 && !force {
		return unpackFail(ErrDestinationNotEmpty, fmt.Sprintf("%s: %s (use --force to write into it)", ErrDestinationNotEmpty, dir))
	}
	return nil
}

func checkDestSymlinks(dir string, files map[string][]byte) error {
	if _, err := os.Lstat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat destination %s: %w", dir, err)
	}
	for _, rel := range sortedKeys(files) {
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			return fmt.Errorf("cannot write %s: path escapes %s", rel, dir)
		}
		parts := strings.Split(rel, "/")
		cur := dir
		for i, part := range parts {
			cur = filepath.Join(cur, part)
			info, err := os.Lstat(cur)
			if err != nil {
				if os.IsNotExist(err) {
					break
				}
				return fmt.Errorf("failed to stat %s: %w", rel, err)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				shown := strings.Join(parts[:i+1], "/")
				if i < len(parts)-1 || info.Mode()&os.ModeSymlink != 0 {
					return fmt.Errorf("cannot write %s: %s is a symlink", rel, shown)
				}
			}
			if i < len(parts)-1 && !info.IsDir() {
				return fmt.Errorf("cannot write %s: %s is not a directory", rel, strings.Join(parts[:i+1], "/"))
			}
			if i == len(parts)-1 && !info.Mode().IsRegular() {
				return fmt.Errorf("cannot write %s: %s is not a regular file", rel, rel)
			}
		}
	}
	return nil
}
