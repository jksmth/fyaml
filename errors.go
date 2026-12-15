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

	// ErrInvalidQuotePreference is returned when QuotePreference is not 'single', 'double', or 'legacy'.
	ErrInvalidQuotePreference = errors.New("invalid quote preference")

	// ErrInvalidIndent is returned when Indent is less than 1.
	ErrInvalidIndent = errors.New("invalid indent")

	// ErrCheckMismatch is returned when Check() finds differences between
	// generated output and expected content.
	ErrCheckMismatch = errors.New("output mismatch")

	// ErrFileRequired is returned when UnpackOptions.File is empty.
	ErrFileRequired = errors.New("input file is required")

	// ErrDestinationNotEmpty is returned when the unpack destination directory
	// is non-empty and Force is false.
	ErrDestinationNotEmpty = errors.New("destination directory is not empty")

	// ErrInvalidSplitPath is returned when a --split path cannot be parsed.
	ErrInvalidSplitPath = errors.New("invalid split path")

	// ErrListSplittingUnsupported is returned when a --split path uses v2 list bracket syntax.
	ErrListSplittingUnsupported = errors.New("list splitting needs v2")

	// ErrSelfCheckFailed is returned when packing the unpacked output does not
	// match the preserve-mode rendering of the input document.
	ErrSelfCheckFailed = errors.New("unpack self-check failed")
)
