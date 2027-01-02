package unpack

import (
	"errors"
	"fmt"
)

// Sentinel errors for unpack. The root package maps these to its public sentinels.
var (
	ErrFileRequired           = errors.New("file is required")
	ErrDirectoryRequired      = errors.New("directory is required")
	ErrDestinationNotEmpty    = errors.New("destination is not empty")
	ErrDestinationSymlink     = errors.New("destination is a symlink")
	ErrDestinationNotDir      = errors.New("destination is not a directory")
	ErrUnpackInvalidYAML      = errors.New("invalid YAML input")
	ErrUnpackUnsupportedInput = errors.New("unsupported unpack input")
	ErrInvalidSplitPath       = errors.New("invalid split path")
	ErrSplitPathUnmatched     = errors.New("split path matched no key")
	ErrUnpackSelfCheck        = errors.New("unpack self-check failed")
	ErrInvalidYAMLVersion     = errors.New("invalid YAML version")
)

func validateYAMLVersion(v string) error {
	switch v {
	case "", "auto", "1.1", "1.2":
		return nil
	default:
		return fmt.Errorf("%w: %q (must be 'auto', '1.1', or '1.2')", ErrInvalidYAMLVersion, v)
	}
}
