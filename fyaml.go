package fyaml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
//   - MergeStrategy defaults to MergeShallow
//   - Includes defaults to IncludesOn
//   - Indent defaults to 2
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
	if opts.MergeStrategy == "" {
		opts.MergeStrategy = MergeShallow
	}
	if opts.Includes == "" {
		opts.Includes = IncludesOn
	}
	if opts.Indent == 0 {
		opts.Indent = 2
	}

	// Validate indent (after defaults applied, must be positive)
	if opts.Indent < 1 {
		return nil, fmt.Errorf("%w: %d (must be positive)", ErrInvalidIndent, opts.Indent)
	}

	// Use no-op logger if not provided
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	// Validate format
	if opts.Format != FormatYAML && opts.Format != FormatJSON {
		return nil, fmt.Errorf("%w: %s (must be 'yaml' or 'json')", ErrInvalidFormat, opts.Format)
	}

	// Validate mode
	if opts.Mode != ModeCanonical && opts.Mode != ModePreserve {
		return nil, fmt.Errorf("%w: %s (must be 'canonical' or 'preserve')", ErrInvalidMode, opts.Mode)
	}

	// Validate merge strategy
	if opts.MergeStrategy != MergeShallow && opts.MergeStrategy != MergeDeep {
		return nil, fmt.Errorf("%w: %s (must be 'shallow' or 'deep')", ErrInvalidMergeStrategy, opts.MergeStrategy)
	}

	// Validate includes
	if opts.Includes != IncludesOn && opts.Includes != IncludesOff {
		return nil, fmt.Errorf("%w: %s (must be 'on' or 'off')", ErrInvalidIncludes, opts.Includes)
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
	if opts.MergeStrategy == MergeDeep {
		mergeStrategy = filetree.MergeDeep
	}

	// Create processing options
	procOpts := &filetree.Options{
		EnableIncludes:         opts.Includes == IncludesOn,
		Chroot:                 chroot,
		PackDir:                absDir,
		ConvertBooleans:        opts.ConvertBooleans,
		Mode:                   mode,
		MergeStrategy:          mergeStrategy,
		EnableAnchors:          opts.EnableAnchors,
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		Indent:                 opts.Indent,
		CompactSeqIndent:       opts.CompactSeqIndent,
		QuotePreference:        opts.QuotePreference,
		LineWidth:              opts.LineWidth,
		Logger:                 log,
	}

	// Check for context cancellation before marshaling
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}

	// Get the marshaled data structure (avoids circular references)
	marshaledData, err := tree.Marshal(procOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal tree: %w", err)
	}

	// Marshal based on format
	result, err := marshalToFormat(marshaledData, opts.Format, procOpts)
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
			if opts.EnableAnchors {
				return nil, fmt.Errorf("%w\n"+
					"In preserve mode with --enable-anchors, anchor definitions must appear before their aliases.\n"+
					"Consider reorganizing files or using --mode canonical", baseErr)
			}
			return nil, baseErr
		}
	}

	return result, nil
}

// handleEmptyOutput returns the appropriate empty output for the given format.
func handleEmptyOutput(dir string, format Format, log Logger) ([]byte, error) {
	log.Warnf("no YAML/JSON files found in directory: %s", dir)
	if format == FormatJSON {
		return []byte("null\n"), nil
	}
	return []byte{}, nil
}

// marshalToFormat marshals data to the specified format.
// data can be *yaml.Node (preserve mode) or interface{} (canonical mode).
// styleOpts provides indent, compactSeqIndent, quotePreference, and lineWidth.
// Only indent applies to JSON. Line width, quoting, and sequence style are YAML-only.
func marshalToFormat(data interface{}, format Format, styleOpts *filetree.Options) ([]byte, error) {
	switch format {
	case FormatJSON:
		// JSON doesn't support comments or binary tags. Preserve mode still
		// holds a yaml.Node here; decode it without turning !!binary into raw
		// bytes (encoding/json would replace non-UTF-8 with U+FFFD).
		jsonData := data
		if node, ok := data.(*yaml.Node); ok {
			// Handle nil node (can happen in preserve mode with empty trees)
			if node == nil {
				jsonData = nil
			} else {
				decoded, err := filetree.DecodePreservingBinary(node)
				if err != nil {
					return nil, fmt.Errorf("failed to decode node for JSON: %w", err)
				}
				jsonData = decoded
			}
		}
		// JSON only supports string keys, so normalize any non-string keys
		normalizedData := normalizeKeys(jsonData)
		indentStr := strings.Repeat(" ", styleOpts.EffectiveIndent())
		return json.MarshalIndent(normalizedData, "", indentStr)
	case FormatYAML:
		var buf bytes.Buffer
		dumper, err := yaml.NewDumper(&buf, styleOpts.DumperOptions()...)
		if err != nil {
			return nil, err
		}
		toEncode := data
		if node, ok := data.(*yaml.Node); ok {
			toEncode = node
		}
		if err := dumper.Dump(toEncode); err != nil {
			_ = dumper.Close()
			return nil, err
		}
		if err := dumper.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	default:
		// Should never happen due to early validation, but be safe
		return nil, fmt.Errorf("%w: %s", ErrInvalidFormat, format)
	}
}

// validateYAML attempts to decode the YAML to check if it's valid.
// Returns an error if the YAML is invalid, nil if valid.
// If validation fails and the logger is verbose, logs the invalid YAML to stderr.
func validateYAML(yamlBytes []byte, log Logger) error {
	if len(yamlBytes) == 0 {
		return nil // Empty YAML is valid
	}
	loader, err := yaml.NewLoader(bytes.NewReader(yamlBytes))
	if err != nil {
		return err
	}
	var v interface{}
	for {
		if err := loader.Load(&v); err != nil {
			if err == io.EOF {
				break
			}
			// Log invalid YAML to stderr if verbose logging is enabled
			if log != nil {
				log.Debugf("Invalid YAML content:\n%s", string(yamlBytes))
			}
			return err
		}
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

// normalizeKeys recursively converts all map keys to strings.
// This is required for JSON output because JSON only supports string keys.
// YAML allows non-string keys (numbers, booleans, etc.), so this function
// converts them using fmt.Sprintf("%v", key).
//
// !!binary values are left as-is. Their String method supplies the base64
// text when one is used as a key, and MarshalJSON writes that text for values.
//
// Example: map[interface{}]interface{}{123: "value"} becomes map[string]interface{}{"123": "value"}
func normalizeKeys(v interface{}) interface{} {
	switch val := v.(type) {
	case map[interface{}]interface{}:
		result := make(map[string]interface{})
		for k, v := range val {
			result[fmt.Sprintf("%v", k)] = normalizeKeys(v)
		}
		return result
	case map[string]interface{}:
		result := make(map[string]interface{})
		for k, v := range val {
			result[k] = normalizeKeys(v)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, elem := range val {
			result[i] = normalizeKeys(elem)
		}
		return result
	default:
		return v
	}
}
