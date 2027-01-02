package fyaml

import (
	"context"
	"errors"
	"fmt"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/unpack"
)

// UnpackOptions configures how a YAML file is split into a folder tree.
// Unset fields use the documented defaults.
//
// List splitting will be added later. Paths such as groups[name],
// rules[labels.severity] and items[] already parse, and Unpack rejects them
// until that support lands.
type UnpackOptions struct {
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
	// UnpackReasonNotExtracted means a map stayed whole in its parent @ file
	// because none of its children could be split.
	UnpackReasonNotExtracted UnpackReason = "not-extracted"
	// UnpackReasonEmptyMap means an empty map stayed because a packed file
	// or folder cannot hold one.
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
	// Path is --split syntax when the key is a selectable scalar. An alias key,
	// a key that is not a scalar, or a key that contains both kinds of quote
	// has no --split form, so its path is display-only.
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
	// EmptyRoot is true when the input was an empty map and Unpack wrote a
	// single @ file.
	EmptyRoot bool
}

// Tree returns the planned directory tree printed by --dry-run.
// The exact wording may change between releases.
func (r *UnpackResult) Tree() string {
	if r == nil {
		return ""
	}
	return unpackResult(r).Tree()
}

// Summary returns the CLI summary rendered from the result fields.
// The exact wording may change between releases.
func (r *UnpackResult) Summary() string {
	if r == nil {
		return ""
	}
	return unpackResult(r).Summary()
}

// Unpack splits a YAML file into a folder tree that pack can render back.
//
// Unpack is best effort and always verified. It splits map values, leaves
// scalars, lists, anchored maps, unsafe names and commented keys in the parent
// @ file, then packs the planned tree and the input in preserve mode and in
// canonical mode and compares them. If they differ, Unpack writes nothing and
// returns ErrUnpackSelfCheck.
//
// UnpackOptions.File and UnpackOptions.Dir are required. Dir must be a new or
// empty folder. An empty Split splits each top-level map one level. DryRun
// runs the same destination checks as a write and skips writing.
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
	if err := opts.YAMLVersion.validate(); err != nil {
		return nil, err
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	result, err := unpack.Unpack(ctx, unpack.Options{
		File:        opts.File,
		Dir:         opts.Dir,
		Split:       opts.Split,
		DryRun:      opts.DryRun,
		YAMLVersion: string(opts.YAMLVersion),
		Logger:      log,
		Pack:        packForUnpack,
	})
	if err != nil {
		return nil, mapUnpackError(err)
	}
	return publicUnpackResult(result), nil
}

func packForUnpack(ctx context.Context, req unpack.PackRequest) ([]byte, error) {
	includes := IncludesOn
	if req.IncludesOff {
		includes = IncludesOff
	}
	return Pack(ctx, PackOptions{
		Dir:         req.Dir,
		Mode:        Mode(req.Mode),
		Includes:    includes,
		YAMLVersion: YAMLVersion(req.YAMLVersion),
		Logger:      logger.Nop(),
	})
}

func publicUnpackResult(r *unpack.Result) *UnpackResult {
	if r == nil {
		return nil
	}
	splits := make([]UnpackSplit, len(r.Splits))
	for i, s := range r.Splits {
		splits[i] = UnpackSplit{Path: s.Path, Files: s.Files, Kind: UnpackSplitKind(s.Kind)}
	}
	kept := make([]UnpackKept, len(r.Kept))
	for i, k := range r.Kept {
		kept[i] = UnpackKept{Path: k.Path, Reason: UnpackReason(k.Reason), Message: k.Message}
	}
	includes := IncludesOn
	if r.PackBack.IncludesOff {
		includes = IncludesOff
	}
	return &UnpackResult{
		Files:     r.Files,
		Splits:    splits,
		Kept:      kept,
		Reordered: r.Reordered,
		EmptyRoot: r.EmptyRoot,
		PackBack: UnpackPackBack{
			Options: PackOptions{
				Dir:         r.PackBack.Dir,
				Mode:        ModePreserve,
				Includes:    includes,
				YAMLVersion: YAMLVersion(r.PackBack.YAMLVersion),
			},
			Flags: r.PackBack.Flags,
		},
	}
}

func unpackResult(r *UnpackResult) *unpack.Result {
	splits := make([]unpack.Split, len(r.Splits))
	for i, s := range r.Splits {
		splits[i] = unpack.Split{Path: s.Path, Files: s.Files, Kind: unpack.SplitKind(s.Kind)}
	}
	kept := make([]unpack.Kept, len(r.Kept))
	for i, k := range r.Kept {
		kept[i] = unpack.Kept{Path: k.Path, Reason: unpack.Reason(k.Reason), Message: k.Message}
	}
	return &unpack.Result{
		Files:     r.Files,
		Splits:    splits,
		Kept:      kept,
		Reordered: r.Reordered,
		EmptyRoot: r.EmptyRoot,
		PackBack: unpack.PackBack{
			Dir:         r.PackBack.Options.Dir,
			IncludesOff: r.PackBack.Options.Includes == IncludesOff,
			YAMLVersion: string(r.PackBack.Options.YAMLVersion),
			Flags:       r.PackBack.Flags,
		},
	}
}

type remappedError struct {
	err error
	to  error
}

func (e remappedError) Error() string        { return e.err.Error() }
func (e remappedError) Unwrap() error        { return e.err }
func (e remappedError) Is(target error) bool { return target == e.to }

func mapUnpackError(err error) error {
	if err == nil {
		return nil
	}
	for _, pair := range []struct{ from, to error }{
		{unpack.ErrFileRequired, ErrFileRequired},
		{unpack.ErrDirectoryRequired, ErrDirectoryRequired},
		{unpack.ErrDestinationNotEmpty, ErrDestinationNotEmpty},
		{unpack.ErrDestinationSymlink, ErrDestinationSymlink},
		{unpack.ErrDestinationNotDir, ErrDestinationNotDir},
		{unpack.ErrUnpackInvalidYAML, ErrUnpackInvalidYAML},
		{unpack.ErrUnpackUnsupportedInput, ErrUnpackUnsupportedInput},
		{unpack.ErrInvalidSplitPath, ErrInvalidSplitPath},
		{unpack.ErrSplitPathUnmatched, ErrSplitPathUnmatched},
		{unpack.ErrUnpackSelfCheck, ErrUnpackSelfCheck},
		{unpack.ErrInvalidYAMLVersion, ErrInvalidYAMLVersion},
	} {
		if errors.Is(err, pair.from) {
			return remappedError{err: err, to: pair.to}
		}
	}
	return err
}
