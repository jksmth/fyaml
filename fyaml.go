package fyaml

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
)

// Pack compiles a directory of YAML/JSON files into a single document.
//
// Pack is safe for concurrent use by multiple goroutines, provided that
// each call uses a separate PackOptions instance. If multiple goroutines
// share the same Logger instance, log output may interleave (this does not
// affect correctness, only log formatting).
//
// The context can be used to cancel the operation. If the context is canceled,
// Pack will return an error wrapping context.Canceled or context.DeadlineExceeded.
//
// PackOptions.Dir is required. All other options have sensible defaults:
//   - Format defaults to FormatYAML
//   - Mode defaults to ModeCanonical
//   - Merge defaults to MergeShallow
//   - Includes defaults to IncludesOn
//   - YAMLVersion defaults to YAMLVersionAuto
//   - Anchors defaults to AnchorsGlobal
//   - NormalizeValues defaults to false
//   - Indent defaults to 2
//   - IndentLists defaults to IndentListsOff (compact block sequences)
//   - Quote defaults to QuoteSingle
//   - LineWidth defaults to 0 (no wrapping; a negative value also disables wrapping)
//   - Logger defaults to a no-op logger if nil
//   - FollowExternalSymlinks defaults to false (outside file symlinks fail the pack)
//
// Returns the packed document as bytes, or an error if packing fails.
func Pack(ctx context.Context, opts PackOptions) ([]byte, error) {
	// Check for context cancellation
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}

	// Validate directory first
	if opts.Dir == "" {
		return nil, fmt.Errorf("%w", ErrDirectoryRequired)
	}

	// Apply defaults
	if opts.Format == "" {
		opts.Format = FormatYAML
	}
	if opts.Mode == "" {
		opts.Mode = ModeCanonical
	}
	if opts.Merge == "" {
		opts.Merge = MergeShallow
	}
	if opts.Includes == "" {
		opts.Includes = IncludesOn
	}
	if opts.YAMLVersion == "" {
		opts.YAMLVersion = YAMLVersionAuto
	}
	if opts.Anchors == "" {
		opts.Anchors = AnchorsGlobal
	}
	if opts.Quote == "" {
		opts.Quote = QuoteSingle
	}
	if opts.IndentLists == "" {
		opts.IndentLists = IndentListsOff
	}
	if opts.Indent == 0 {
		opts.Indent = 2
	}

	// Use no-op logger if not provided
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	// Validate format
	if opts.Format != FormatYAML && opts.Format != FormatJSON {
		return nil, fmt.Errorf("%w: %q (must be 'yaml' or 'json')", ErrInvalidFormat, opts.Format)
	}

	// Validate mode
	if opts.Mode != ModeCanonical && opts.Mode != ModePreserve {
		return nil, fmt.Errorf("%w: %q (must be 'canonical' or 'preserve')", ErrInvalidMode, opts.Mode)
	}

	// Validate merge strategy
	if opts.Merge != MergeShallow && opts.Merge != MergeDeep {
		return nil, fmt.Errorf("%w: %q (must be 'shallow' or 'deep')", ErrInvalidMergeStrategy, opts.Merge)
	}

	// Validate includes
	if opts.Includes != IncludesOn && opts.Includes != IncludesOff {
		return nil, fmt.Errorf("%w: %q (must be 'on' or 'off')", ErrInvalidIncludes, opts.Includes)
	}

	if opts.YAMLVersion != YAMLVersionAuto && opts.YAMLVersion != YAMLVersion11 && opts.YAMLVersion != YAMLVersion12 {
		return nil, fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, opts.YAMLVersion)
	}

	if opts.Anchors != AnchorsDocument && opts.Anchors != AnchorsFile && opts.Anchors != AnchorsFolder && opts.Anchors != AnchorsGlobal {
		return nil, fmt.Errorf("%w: %q (must be 'document', 'file', 'folder', or 'global')", ErrInvalidAnchors, opts.Anchors)
	}

	if opts.NormalizeValues && opts.Mode == ModePreserve {
		return nil, ErrNormalizeValuesPreserve
	}

	// Validate quote
	if opts.Quote != QuoteSingle && opts.Quote != QuoteDouble && opts.Quote != QuoteLegacy {
		return nil, fmt.Errorf("%w: %q (must be 'single', 'double', or 'legacy')", ErrInvalidQuote, opts.Quote)
	}

	if opts.IndentLists != IndentListsOn && opts.IndentLists != IndentListsOff {
		return nil, fmt.Errorf("%w: %q (must be 'on' or 'off')", ErrInvalidIndentLists, opts.IndentLists)
	}

	// Validate indent after defaults. YAML is 2-9; JSON is 1 and above.
	if err := validateIndent(opts.Format, opts.Indent); err != nil {
		return nil, err
	}

	// Check for context cancellation before I/O operations
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}

	// Resolve dir to absolute path
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve directory path: %w", err)
	}

	// Determine chroot boundary (defaults to Dir if not set)
	chroot := absDir // Default to Dir (backward compatible)
	if opts.Chroot != "" {
		absChroot, err := filepath.Abs(opts.Chroot)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve chroot path: %w", err)
		}
		chroot = absChroot
	}

	// Build the filetree
	tree, err := filetree.NewTree(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to build filetree: %w", err)
	}

	// Handle empty directory
	if tree == nil {
		return handleEmptyOutput(opts.Dir, opts.Format, log)
	}

	// Convert public types to internal types
	mode := filetree.ModeCanonical
	if opts.Mode == ModePreserve {
		mode = filetree.ModePreserve
	}

	mergeStrategy := filetree.MergeShallow
	if opts.Merge == MergeDeep {
		mergeStrategy = filetree.MergeDeep
	}

	// Create processing options
	procOpts := &filetree.Options{
		EnableIncludes:         opts.Includes == IncludesOn,
		Chroot:                 chroot,
		PackDir:                absDir,
		YAMLVersion:            string(opts.YAMLVersion),
		NormalizeValues:        opts.NormalizeValues,
		Mode:                   mode,
		MergeStrategy:          mergeStrategy,
		Anchors:                string(opts.Anchors),
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		Indent:                 opts.Indent,
		IndentLists:            string(opts.IndentLists),
		QuotePreference:        string(opts.Quote),
		LineWidth:              opts.LineWidth,
		JSON:                   opts.Format == FormatJSON,
		Logger:                 log,
	}

	// Check for context cancellation before marshaling
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}

	// Get the marshaled data structure (avoids circular references)
	node, err := tree.Marshal(procOpts)
	if err != nil {
		var reserved *filetree.ReservedTagError
		if errors.As(err, &reserved) {
			return nil, reserved
		}
		var mergeConflict *filetree.PreserveMergeError
		if errors.As(err, &mergeConflict) {
			return nil, mergeConflict
		}
		var folderClash *filetree.FolderKeyError
		if errors.As(err, &folderClash) {
			return nil, folderClash
		}
		return nil, fmt.Errorf("failed to marshal tree: %w", err)
	}

	// Marshal based on format
	result, err := marshalToFormat(node, opts.Format, procOpts)
	if err != nil {
		return nil, err
	}

	// Check if result is effectively empty and handle accordingly
	if strings.TrimSpace(string(result)) == "null" {
		return handleEmptyOutput(opts.Dir, opts.Format, log)
	}

	// Validate output in preserve mode with YAML format
	// This catches issues like invalid anchor/alias ordering
	if opts.Mode == ModePreserve && opts.Format == FormatYAML {
		if err := validateYAML(result, log); err != nil {
			baseErr := fmt.Errorf("output YAML is invalid: %w\n"+
				"Enable --verbose flag to see the invalid YAML content", err)
			if opts.Anchors == AnchorsFile || opts.Anchors == AnchorsFolder || opts.Anchors == AnchorsGlobal {
				return nil, fmt.Errorf("%w\n"+
					"In preserve mode with --anchors file, folder, or global, anchor definitions must appear before their aliases.\n"+
					"Consider reorganizing files or using --mode canonical", baseErr)
			}
			return nil, baseErr
		}
		if dup := duplicateAnchorLocs(node, procOpts); dup != "" {
			if err := checkPreserveReadsBack(ctx, opts, result, dup); err != nil {
				return nil, err
			}
		}
	}

	return result, nil
}

// checkPreserveReadsBack re-parses preserve YAML and compares the resolved
// values with a canonical pack of the same tree. Folder-scoped reuse of an
// anchor name can write two &name definitions into one document; a YAML
// reader would then bind aliases to the later definition. Fail instead of
// writing output that reads back differently.
func checkPreserveReadsBack(ctx context.Context, opts PackOptions, preserve []byte, dup string) error {
	if len(bytes.TrimSpace(preserve)) == 0 {
		return nil
	}
	var preserved any
	if err := yaml.Unmarshal(preserve, &preserved); err != nil {
		return nil
	}
	canonOpts := opts
	canonOpts.Mode = ModeCanonical
	canonOpts.Format = FormatYAML
	canonOpts.Logger = logger.Nop()
	canonical, err := Pack(ctx, canonOpts)
	if err != nil {
		return err
	}
	var canon any
	if err := yaml.Unmarshal(canonical, &canon); err != nil {
		return err
	}
	if !yamlValuesEqual(preserved, canon) {
		return fmt.Errorf("preserve output defines anchor %s more than once and would read back differently; use --mode canonical or unique anchor names", dup)
	}
	return nil
}

// duplicateAnchorLocs returns a description of the first anchor name written
// twice in n, with both line:col positions, or "" if every name is unique.
func duplicateAnchorLocs(n *yaml.Node, opts *filetree.Options) string {
	seen := map[string]*yaml.Node{}
	var found string
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil || found != "" {
			return
		}
		if n.Anchor != "" {
			if prev, ok := seen[n.Anchor]; ok {
				found = fmt.Sprintf("%q at %s and %s", n.Anchor, filetree.PackedAnchorLoc(prev, opts), filetree.PackedAnchorLoc(n, opts))
				return
			}
			seen[n.Anchor] = n
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(n)
	return found
}

func yamlValuesEqual(a, b any) bool {
	return fmt.Sprintf("%#v", normalizeYAMLValue(a)) == fmt.Sprintf("%#v", normalizeYAMLValue(b))
}

func normalizeYAMLValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeYAMLValue(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalizeYAMLValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeYAMLValue(val)
		}
		return out
	default:
		return v
	}
}

func validateIndent(format Format, indent int) error {
	if format == FormatJSON {
		if indent < 1 {
			return fmt.Errorf("%w: %d (must be at least 1)", ErrInvalidIndent, indent)
		}
		return nil
	}
	if indent < 2 || indent > 9 {
		return fmt.Errorf("%w: %d (must be 2-9 for YAML)", ErrInvalidIndent, indent)
	}
	return nil
}

// handleEmptyOutput returns the appropriate empty output for the given format.
func handleEmptyOutput(dir string, format Format, log Logger) ([]byte, error) {
	log.Warnf("no YAML/JSON files found in directory: %s", dir)
	if format == FormatJSON {
		return []byte("null\n"), nil
	}
	return []byte{}, nil
}

// marshalToFormat encodes the node returned by filetree's Marshal.
// styleOpts provides the mode, indent, indentLists, quotePreference, and lineWidth.
// Only the mode and indent apply to JSON. Line width, quoting, and sequence style are YAML-only.
func marshalToFormat(node *yaml.Node, format Format, styleOpts *filetree.Options) ([]byte, error) {
	switch format {
	case FormatJSON:
		return filetree.EncodeJSON(node, styleOpts)
	case FormatYAML:
		return filetree.EncodeYAML(node, styleOpts)
	default:
		// Should never happen due to early validation, but be safe
		return nil, fmt.Errorf("%w: %s", ErrInvalidFormat, format)
	}
}

// validateYAML attempts to decode the YAML to check if it's valid.
// Returns an error if the YAML is invalid, nil if valid.
// If validation fails and the logger is verbose, logs the invalid YAML to stderr.
// Keys are unique by type and value, so 1 and "1" may both appear.
func validateYAML(yamlBytes []byte, log Logger) error {
	if err := filetree.CheckPackedYAML(yamlBytes); err != nil {
		// Log invalid YAML to stderr if verbose logging is enabled
		if log != nil {
			log.Debugf("Invalid YAML content:\n%s", string(yamlBytes))
		}
		return err
	}
	return nil
}

// Check compares generated output with expected content using exact byte comparison.
// Returns ErrCheckMismatch if contents don't match.
// Whitespace differences will be detected as mismatches.
// opts.Format is used to normalize empty expected content to match format-specific empty output.
// opts defaults to FormatYAML if Format is empty.
func Check(generated []byte, expected []byte, opts CheckOptions) error {
	// Apply format default
	format := opts.Format
	if format == "" {
		format = FormatYAML
	}

	// Normalize empty input to match format-specific empty output
	// JSON format returns "null\n" for empty output, YAML returns empty bytes
	if len(expected) == 0 {
		if format == FormatJSON {
			expected = []byte("null\n")
		}
		// YAML format returns empty bytes, so no change needed
	}

	// Compare contents
	// TODO: When adding options like IgnoreWhitespace, implement them here
	if string(expected) != string(generated) {
		return ErrCheckMismatch
	}
	return nil
}
