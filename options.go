package fyaml

import "fmt"

// Format specifies the output format for the packed document.
type Format string

const (
	// FormatYAML outputs YAML format (default).
	FormatYAML Format = "yaml"
	// FormatJSON outputs JSON format.
	FormatJSON Format = "json"
)

// Mode controls the output behavior of the packed document.
type Mode string

const (
	// ModeCanonical produces canonical output with sorted keys and no comments (default).
	ModeCanonical Mode = "canonical"
	// ModePreserve preserves authored key order and comments.
	ModePreserve Mode = "preserve"
)

// MergeStrategy controls how maps are merged when multiple files contribute to the same key.
type MergeStrategy string

const (
	// MergeShallow uses "last wins" behavior - later values completely replace earlier ones (default).
	MergeShallow MergeStrategy = "shallow"
	// MergeDeep recursively merges nested maps, only replacing values at the leaf level.
	MergeDeep MergeStrategy = "deep"
)

// PackOptions configures how a directory is packed into a single document.
type PackOptions struct {
	// Dir is the directory to pack (required).
	Dir string

	// Format specifies the output format. Defaults to FormatYAML if empty.
	Format Format

	// Mode controls output behavior. Defaults to ModeCanonical if empty.
	Mode Mode

	// MergeStrategy controls merge behavior. Defaults to MergeShallow if empty.
	MergeStrategy MergeStrategy

	// EnableIncludes processes !include, !include-text, and <<include()>> directives.
	// When false, those forms stay in the document. A warning is logged for each
	// !include tag, !include-text tag, and scalar that contains one or more
	// <<include()>> directives. A nil Logger drops the warning.
	EnableIncludes bool

	// ConvertBooleans converts unquoted YAML 1.1 booleans (on/off, yes/no) to YAML 1.2 (true/false).
	ConvertBooleans bool

	// EnableAnchors enables anchor references across different files.
	// When enabled, anchors defined in one file can be referenced as aliases in another file.
	// When disabled, an alias whose anchor is defined in another file fails with an
	// error that names that file and --enable-anchors. An unknown alias that no
	// other file defines keeps the ordinary unknown-anchor error.
	EnableAnchors bool

	// FollowExternalSymlinks packs file symlinks whose targets resolve outside
	// the pack directory. The default (false) fails the pack for those links.
	// Directory symlinks are never followed. Dangling file symlinks always fail
	// the pack. This option applies to files in the tree only; !include,
	// !include-text, and <<include()>> are unchanged.
	FollowExternalSymlinks bool

	// Indent is the number of spaces for indentation. Defaults to 2 if zero.
	// For YAML, the value is passed to go-yaml v4 which requires 2-9; values outside
	// that range produce an error from the library. For JSON, any value >= 1 is accepted.
	Indent int

	// CompactSeqIndent controls sequence indentation in YAML output.
	// nil = non-compact (false, v3-style "  - "). true = compact v4-style "- ".
	CompactSeqIndent *bool

	// QuotePreference controls string quoting in YAML output.
	// "" = legacy (default, v3-compatible). "single" = QuoteSingle. "double" = QuoteDouble.
	QuotePreference string

	// LineWidth is the preferred column width for wrapping long plain scalars
	// in YAML output. 0 (the default) and any negative value disable wrapping.
	// A positive value is passed to go-yaml v4 as WithLineWidth. JSON output
	// ignores this field.
	LineWidth int

	// Chroot is the security/confinement boundary (like chroot).
	// If empty, defaults to Dir (current behavior).
	// If set, allows includes and other operations from outside Dir but within Chroot.
	// Does NOT affect what gets packed - that's still controlled by Dir.
	// Does NOT affect path resolution - relative paths in !include tags remain
	// relative to the file containing the tag (for portability).
	Chroot string

	// Logger is an optional logger for verbose output. If nil, no logging is performed.
	Logger Logger
}

// ParseFormat parses a format string and returns the corresponding Format.
// Returns an error if the format is invalid.
func ParseFormat(s string) (Format, error) {
	switch s {
	case "yaml":
		return FormatYAML, nil
	case "json":
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("%w: %s (must be 'yaml' or 'json')", ErrInvalidFormat, s)
	}
}

// ParseMode parses a mode string and returns the corresponding Mode.
// Returns an error if the mode is invalid.
func ParseMode(s string) (Mode, error) {
	switch s {
	case "canonical":
		return ModeCanonical, nil
	case "preserve":
		return ModePreserve, nil
	default:
		return "", fmt.Errorf("%w: %s (must be 'canonical' or 'preserve')", ErrInvalidMode, s)
	}
}

// ParseMergeStrategy parses a merge strategy string and returns the corresponding MergeStrategy.
// Returns an error if the strategy is invalid.
func ParseMergeStrategy(s string) (MergeStrategy, error) {
	switch s {
	case "shallow":
		return MergeShallow, nil
	case "deep":
		return MergeDeep, nil
	default:
		return "", fmt.Errorf("%w: %s (must be 'shallow' or 'deep')", ErrInvalidMergeStrategy, s)
	}
}

// ParseQuotePreference parses a quote preference string for YAML output.
// Accepted values: "" (empty, defaults to legacy), "single", "double", "legacy". Returns an error otherwise.
func ParseQuotePreference(s string) (string, error) {
	if s == "" {
		return "", nil // Empty string is valid, defaults to legacy in DumperOptions
	}
	switch s {
	case "single", "double", "legacy":
		return s, nil
	default:
		return "", fmt.Errorf("%w: %s (must be 'single', 'double', or 'legacy')", ErrInvalidQuotePreference, s)
	}
}

// CheckOptions configures how Check compares content.
// Zero value provides default behavior (exact byte comparison, YAML format).
type CheckOptions struct {
	// Format specifies the format used for normalization.
	// Defaults to FormatYAML if empty.
	// Used to normalize empty expected content to match format-specific empty output.
	Format Format

	// Future options can be added here without breaking changes.
	// For example: IgnoreWhitespace bool
}

// UnpackOptions configures how a single YAML document is unpacked into an FYAML directory tree.
type UnpackOptions struct {
	// File is the input YAML file path (required).
	File string

	// Dir is the destination directory path (required).
	Dir string

	// Split specifies dotted paths to split (e.g. "jobs", "jobs.*", "services.*.environment").
	// When empty, each top-level map is split one level.
	Split []string

	// DryRun plans and self-checks the unpack without writing to Dir.
	DryRun bool

	// Force allows writing into a non-empty destination directory.
	Force bool

	// NoOrderPrefix disables numeric ordering prefixes for v2 list splitting.
	NoOrderPrefix bool

	// Indent is the number of spaces for YAML indentation. Defaults to 2 if zero.
	Indent int

	// CompactSeqIndent controls sequence indentation in YAML output.
	CompactSeqIndent *bool

	// QuotePreference controls string quoting in YAML output.
	QuotePreference string

	// Logger is an optional logger for verbose output. If nil, no logging is performed.
	Logger Logger
}

// UnpackKept describes a node that remained in its parent @ file during unpack.
type UnpackKept struct {
	// Path is the dotted path of the kept entry.
	Path string
	// Reason explains why the entry was kept in place.
	Reason string
}

// UnpackResult describes the outcome and summary of an Unpack operation.
type UnpackResult struct {
	// Files lists the relative paths (using forward slashes) of files written or planned.
	Files []string

	// SplitPaths lists the dotted paths that were split out into child files/directories.
	SplitPaths []string

	// Kept lists entries kept in parent @ files and why.
	Kept []UnpackKept

	// Reordered lists paths whose child keys will be packed alphabetically in a different order.
	Reordered []string

	// NeedsEnableAnchors is true when cross-file aliases require --enable-anchors to pack.
	NeedsEnableAnchors bool

	// Summary is a human-readable summary of the unpack plan/result.
	Summary string
}
