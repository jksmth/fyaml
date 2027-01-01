package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/logger"
)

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

	// DryRun plans the tree and runs the self-check without writing Dir.
	DryRun bool

	// Force allows writing into a destination that already exists and is not empty.
	// Unpack writes only the planned files and does not delete anything already there.
	Force bool

	// Logger is an optional logger for warnings and verbose output. If nil, no
	// logging is performed.
	Logger Logger

	// afterTempWrite is a test seam. When set, it runs after the planned tree
	// is written to the self-check temporary directory.
	afterTempWrite func(tempDir string)
}

// UnpackSplitKind is the kind of value a split extracted.
type UnpackSplitKind string

const (
	// UnpackSplitMap is a map split. List splits will add another kind later.
	UnpackSplitMap UnpackSplitKind = "map"
)

// UnpackSplit is one map that Unpack split into files or folders.
type UnpackSplit struct {
	// Path is the dotted source path of the split map.
	Path string
	// Files are the file or folder names written under that path.
	// A folder name ends with /.
	Files []string
	// Kind is the split kind. Today the only value is UnpackSplitMap.
	Kind UnpackSplitKind
}

// UnpackReason is why an entry stayed in its parent @ file.
type UnpackReason string

const (
	UnpackReasonNotSelected   UnpackReason = "not selected by --split"
	UnpackReasonNonStringKey  UnpackReason = "non-string key"
	UnpackReasonUnsafeName    UnpackReason = "unsafe file name"
	UnpackReasonEmptyKey      UnpackReason = "empty key"
	UnpackReasonComment       UnpackReason = "has a comment that a folder can't hold"
	UnpackReasonKeyQuoting    UnpackReason = "its quoting can't be kept in a file name"
	UnpackReasonKeyTag        UnpackReason = "its tag can't be kept in a file name"
	UnpackReasonFileNameQuote UnpackReason = "a file name would quote this key"
	UnpackReasonAlias         UnpackReason = "alias"
	UnpackReasonList          UnpackReason = "list"
	UnpackReasonScalar        UnpackReason = "scalar"
	UnpackReasonAnchor        UnpackReason = "anchor on value"
	UnpackReasonCaseCollision UnpackReason = "case-insensitive collision"
	UnpackReasonDuplicateKey  UnpackReason = "duplicate key"
	UnpackReasonNoMapChildren UnpackReason = "no map children to split"
	UnpackReasonEmptyMap      UnpackReason = "empty map"
	UnpackReasonFlowFile      UnpackReason = "flow style can't be kept in a file"
	UnpackReasonFlowFolder    UnpackReason = "flow style can't be kept in a folder"
	UnpackReasonMapTagFile    UnpackReason = "a !!map tag can't be kept in a file"
	UnpackReasonTagFolder     UnpackReason = "its tag can't be kept in a folder"
)

// UnpackKept is one entry that stayed in a parent @ file.
type UnpackKept struct {
	Path    string
	Reason  UnpackReason
	Message string
}

// UnpackPackBack is what a caller needs to pack an unpacked tree back.
type UnpackPackBack struct {
	// Options can be passed to Pack. Dir is the unpack destination.
	Options PackOptions
	// Flags are the equivalent fyaml pack CLI flags, without the directory.
	Flags []string
}

// UnpackResult is the outcome of Unpack.
type UnpackResult struct {
	// Files are the relative paths Unpack wrote, or would write on a dry run.
	Files []string
	// Splits are the maps that were split.
	Splits []UnpackSplit
	// Kept are the entries left in a parent @ file.
	Kept []UnpackKept
	// Reordered are the paths whose keys will pack in file name order.
	Reordered []string
	// PackBack is what is needed to pack the tree back.
	PackBack UnpackPackBack
	// Overwritten are existing destination files that Force replaced.
	Overwritten []string
	// Tree is the planned directory tree, as printed by --dry-run.
	Tree string
	// Summary is the CLI summary, rendered from the fields above.
	Summary string
}

type unpackError struct {
	sentinel error
	msg      string
}

func (e unpackError) Error() string { return e.msg }
func (e unpackError) Unwrap() error { return e.sentinel }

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
		return nil, fmt.Errorf("%w", ErrUnpackFileRequired)
	}
	if opts.Dir == "" {
		return nil, fmt.Errorf("%w", ErrUnpackDirRequired)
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

	root, err := loadUnpackDocument(data, opts.File)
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

	plan, err := planUnpack(root, ext, specs, originals)
	if err != nil {
		return nil, err
	}

	return finishUnpack(ctx, opts, ext, data, plan, log)
}

func finishUnpack(ctx context.Context, opts UnpackOptions, ext string, data []byte, plan *unpackPlan, log Logger) (*UnpackResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	if !opts.DryRun {
		if err := checkDest(opts.Dir, opts.Force); err != nil {
			return nil, err
		}
	}
	rendered, err := renderPlan(plan)
	if err != nil {
		return nil, err
	}
	if err := selfCheckUnpack(ctx, ext, data, rendered, plan.hasInclude, log, opts.afterTempWrite); err != nil {
		return nil, err
	}
	result := buildUnpackResult(plan, rendered, opts.Dir)
	if opts.DryRun {
		return result, nil
	}
	overwritten, err := writeUnpackTree(opts.Dir, rendered, opts.Force)
	if err != nil {
		return nil, err
	}
	result.Overwritten = overwritten
	result.Summary = formatUnpackSummary(result, opts.Dir)
	return result, nil
}

func unpackExt(file string) (string, error) {
	ext := filepath.Ext(file)
	switch strings.ToLower(ext) {
	case ".yml", ".yaml":
		return ext, nil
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
				return unpackFail(ErrListSplitUnsupported, fmt.Sprintf("%s: %s (needs #137)", ErrListSplitUnsupported, originals[i]))
			}
		}
	}
	return nil
}

func loadUnpackDocument(data []byte, filename string) (*yaml.Node, error) {
	loader, err := yaml.NewLoader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", filename, err)
	}
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		if err := loader.Load(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to parse %s: %w", filename, err)
		}
		if len(doc.Content) == 0 {
			continue
		}
		docs = append(docs, doc.Content[0])
	}
	if len(docs) == 0 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("cannot unpack %s: it is empty", filename))
	}
	if len(docs) > 1 {
		return nil, unpackFail(ErrUnpackUnsupportedInput, fmt.Sprintf("multi-document input is not supported: %s", filename))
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

func checkDest(dir string, force bool) error {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to stat destination %s: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read destination %s: %w", dir, err)
	}
	if len(entries) > 0 && !force {
		return unpackFail(ErrUnpackDestNotEmpty, fmt.Sprintf("%s: %s (use --force to write into it)", ErrUnpackDestNotEmpty, dir))
	}
	return nil
}
