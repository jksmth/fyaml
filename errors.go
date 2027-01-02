package fyaml

import "errors"

// Sentinel errors for programmatic error handling.
// Use errors.Is() to check for specific errors:
//
//	result, err := fyaml.Pack(ctx, opts)
//	if err != nil {
//		if errors.Is(err, fyaml.ErrInvalidFormat) {
//			// Handle invalid format error
//		}
//	}
var (
	// ErrDirectoryRequired is returned when Dir is empty or not provided.
	ErrDirectoryRequired = errors.New("directory is required")

	// ErrInvalidFormat is returned when Format is not FormatYAML or FormatJSON.
	ErrInvalidFormat = errors.New("invalid format")

	// ErrInvalidMode is returned when Mode is not ModeCanonical or ModePreserve.
	ErrInvalidMode = errors.New("invalid mode")

	// ErrInvalidMergeStrategy is returned when MergeStrategy is not MergeShallow or MergeDeep.
	ErrInvalidMergeStrategy = errors.New("invalid merge strategy")

	// ErrInvalidIncludes is returned when Includes is not IncludesOn or IncludesOff.
	ErrInvalidIncludes = errors.New("invalid includes setting")

	// ErrInvalidQuote is returned when Quote is not QuoteSingle, QuoteDouble, or QuoteLegacy.
	ErrInvalidQuote = errors.New("invalid quote")

	// ErrInvalidIndentLists is returned when IndentLists is not IndentListsOn or IndentListsOff.
	ErrInvalidIndentLists = errors.New("invalid indent-lists setting")

	// ErrInvalidYAMLVersion is returned when YAMLVersion is not auto, 1.1, or 1.2.
	ErrInvalidYAMLVersion = errors.New("invalid YAML version")

	// ErrInvalidAnchors is returned when Anchors is not document, file, folder, or global.
	ErrInvalidAnchors = errors.New("invalid anchors")

	// ErrNormalizeValuesPreserve is returned when NormalizeValues is true and Mode is ModePreserve.
	ErrNormalizeValuesPreserve = errors.New("normalize-values cannot be used with preserve mode")

	// ErrInvalidIndent is returned when Indent is outside the allowed range
	// (YAML 2-9, JSON 1 and above). Zero means the default of 2.
	ErrInvalidIndent = errors.New("invalid indent")

	// ErrCheckMismatch is returned when Check() finds differences between
	// packed output and expected content. A mismatch is a *CheckMismatchError
	// that unwraps to this sentinel.
	ErrCheckMismatch = errors.New("output mismatch")

	// ErrFileRequired is returned when Unpack File is empty.
	ErrFileRequired = errors.New("file is required")

	// ErrDestinationNotEmpty is returned when the unpack destination exists and is not empty.
	ErrDestinationNotEmpty = errors.New("destination is not empty")

	// ErrDestinationSymlink is returned when the unpack destination is a symlink.
	ErrDestinationSymlink = errors.New("destination is a symlink")

	// ErrDestinationNotDir is returned when the unpack destination exists and is not a directory.
	ErrDestinationNotDir = errors.New("destination is not a directory")

	// ErrUnpackInvalidYAML is returned when the unpack input is not valid YAML,
	// including a map that repeats a key.
	ErrUnpackInvalidYAML = errors.New("invalid YAML input")

	// ErrUnpackUnsupportedInput is returned when the input is a form unpack does
	// not handle: it is empty, JSON, multi-document, or its top level is a list
	// or scalar.
	ErrUnpackUnsupportedInput = errors.New("unsupported unpack input")

	// ErrInvalidSplitPath is returned when a --split path is malformed, or uses
	// a list form such as groups[name], which is not supported yet.
	ErrInvalidSplitPath = errors.New("invalid split path")

	// ErrSplitPathUnmatched is returned when a --split path matches no key.
	ErrSplitPathUnmatched = errors.New("split path matched no key")

	// ErrUnpackSelfCheck is returned when packing the planned tree does not match
	// packing the input, in preserve or canonical mode.
	ErrUnpackSelfCheck = errors.New("unpack self-check failed")
)
