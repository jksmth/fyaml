package fyaml

import "fmt"

// Format specifies the output format for the packed document.
type Format string

const (
	// FormatYAML outputs YAML format (default).
	FormatYAML Format = "yaml"
	// FormatJSON outputs JSON format. JSON has no tags, so custom tags such as !Ref are
	// dropped, their values are kept, and a warning is logged for each.
	FormatJSON Format = "json"
)

// Mode controls the output behavior of the packed document.
type Mode string

const (
	// ModeCanonical produces canonical output with sorted keys and no comments (default).
	// Values keep the text and quotes they were written with, unless NormalizeValues is
	// true. Custom tags such as !Ref are kept.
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

// Quote controls string quoting in YAML output.
type Quote string

const (
	// QuoteLegacy uses mixed quoting.
	QuoteLegacy Quote = "legacy"
	// QuoteSingle prefers single quotes (default).
	QuoteSingle Quote = "single"
	// QuoteDouble prefers double quotes.
	QuoteDouble Quote = "double"
)

// IndentLists controls whether block sequences are indented under their key.
// The zero value is IndentListsOff.
type IndentLists string

const (
	// IndentListsOff writes compact block sequences, aligned with the key (default).
	IndentListsOff IndentLists = "off"
	// IndentListsOn indents block sequences under their key.
	IndentListsOn IndentLists = "on"
)

// YAMLVersion selects how files are read.
// The zero value is YAMLVersionAuto.
type YAMLVersion string

const (
	// YAMLVersionAuto honors a document's %YAML 1.1 directive and reads every
	// other document as YAML 1.2 (default).
	YAMLVersionAuto YAMLVersion = "auto"
	// YAMLVersion11 reads every document as YAML 1.1.
	YAMLVersion11 YAMLVersion = "1.1"
	// YAMLVersion12 reads every document as YAML 1.2 and ignores %YAML headers.
	YAMLVersion12 YAMLVersion = "1.2"
)

// AnchorScope controls how far YAML anchors are shared.
// The zero value is AnchorsGlobal.
type AnchorScope string

const (
	// AnchorsDocument keeps YAML's own rule: an anchor is visible only inside
	// its own --- document.
	AnchorsDocument AnchorScope = "document"
	// AnchorsFile shares anchors across documents of the same file.
	AnchorsFile AnchorScope = "file"
	// AnchorsFolder shares anchors with the file's folder and each parent
	// folder, nearest first. Any file in that folder can define the anchor.
	AnchorsFolder AnchorScope = "folder"
	// AnchorsGlobal shares anchors across the whole tree (default).
	// Lookup is local-first: a nearer level wins, and two definitions at the
	// first level that has the name are an error.
	AnchorsGlobal AnchorScope = "global"
)

// Includes controls whether include directives are processed.
type Includes string

const (
	// IncludesOn processes !include, !include-text, and <<include()>> (default).
	IncludesOn Includes = "on"
	// IncludesOff leaves those forms in the document. A warning is logged for each
	// !include tag, !include-text tag, and scalar that contains one or more
	// <<include()>> directives. A nil Logger drops the warning.
	IncludesOff Includes = "off"
)

// ParseFormat parses a format string and returns the corresponding Format.
// Returns an error if the format is invalid.
func ParseFormat(s string) (Format, error) {
	switch s {
	case "yaml":
		return FormatYAML, nil
	case "json":
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("%w: %q (must be 'yaml' or 'json')", ErrInvalidFormat, s)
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
		return "", fmt.Errorf("%w: %q (must be 'canonical' or 'preserve')", ErrInvalidMode, s)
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
		return "", fmt.Errorf("%w: %q (must be 'shallow' or 'deep')", ErrInvalidMergeStrategy, s)
	}
}

// validate reports whether v is empty, auto, 1.1, or 1.2. Empty means auto.
func (v YAMLVersion) validate() error {
	switch v {
	case "", YAMLVersionAuto, YAMLVersion11, YAMLVersion12:
		return nil
	default:
		return fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, v)
	}
}

// ParseYAMLVersion parses a YAML version string.
// Accepted values: "auto", "1.1", "1.2". An empty string is rejected.
func ParseYAMLVersion(s string) (YAMLVersion, error) {
	switch s {
	case "auto":
		return YAMLVersionAuto, nil
	case "1.1":
		return YAMLVersion11, nil
	case "1.2":
		return YAMLVersion12, nil
	default:
		return "", fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, s)
	}
}

// ParseAnchorScope parses an anchors scope string.
// Accepted values: "document", "file", "folder", "global". An empty string is rejected.
func ParseAnchorScope(s string) (AnchorScope, error) {
	switch s {
	case "document":
		return AnchorsDocument, nil
	case "file":
		return AnchorsFile, nil
	case "folder":
		return AnchorsFolder, nil
	case "global":
		return AnchorsGlobal, nil
	default:
		return "", fmt.Errorf("%w: %q (must be 'document', 'file', 'folder', or 'global')", ErrInvalidAnchors, s)
	}
}

// ParseQuote parses a quote style string for YAML output.
// Accepted values: "single", "double", "legacy". An empty string is rejected.
func ParseQuote(s string) (Quote, error) {
	switch s {
	case "single":
		return QuoteSingle, nil
	case "double":
		return QuoteDouble, nil
	case "legacy":
		return QuoteLegacy, nil
	default:
		return "", fmt.Errorf("%w: %q (must be 'single', 'double', or 'legacy')", ErrInvalidQuote, s)
	}
}
