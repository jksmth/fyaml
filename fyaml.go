package fyaml

import (
	"bytes"
	"context"
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/pack"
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

	if err := opts.YAMLVersion.validate(); err != nil {
		return nil, err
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

	return pack.Run(ctx, pack.Request{
		Dir:                    opts.Dir,
		Format:                 string(opts.Format),
		Mode:                   string(opts.Mode),
		Merge:                  string(opts.Merge),
		Includes:               opts.Includes == IncludesOn,
		YAMLVersion:            string(opts.YAMLVersion),
		Anchors:                string(opts.Anchors),
		NormalizeValues:        opts.NormalizeValues,
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		Indent:                 opts.Indent,
		IndentLists:            string(opts.IndentLists),
		Quote:                  string(opts.Quote),
		LineWidth:              opts.LineWidth,
		Chroot:                 opts.Chroot,
		Logger:                 log,
	})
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
