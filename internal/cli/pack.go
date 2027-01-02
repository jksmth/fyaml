package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/jksmth/fyaml/v2"
	"github.com/jksmth/fyaml/v2/internal/pack"
)

var packCmd = &cobra.Command{
	Use:   "pack [DIR]",
	Short: "Compile directory-structured YAML/JSON into a single file",
	Long: `Pack compiles a directory of YAML/JSON files into a single document.

DIR defaults to the current working directory if not specified.

The output is deterministic - identical directory structures always produce
identical output, with keys sorted alphabetically.

By default, output is YAML. Use --format json to output JSON instead.

!include, !include-text, and <<include(file)>> are processed by default.
Use --includes=false or --no-includes to leave those forms unresolved.

This is an alias for the root command. Both 'fyaml' and 'fyaml pack' work identically.`,
	Args: packArgs,
	RunE: runPack,
}

// handleCheck packs opts and compares the result with an existing file or stdin.
// Returns an error if the file cannot be read (except if it doesn't exist).
// Returns a *fyaml.CheckMismatchError if the contents don't match.
func handleCheck(output string, opts fyaml.PackOptions) error {
	existing, err := readCheckExpected(output)
	if err != nil {
		return err
	}

	err = fyaml.Check(context.Background(), opts, existing)
	if err != nil && !errors.Is(err, fyaml.ErrCheckMismatch) {
		return wrapPackError(err)
	}
	return err
}

func readCheckExpected(output string) ([]byte, error) {
	// Determine source: stdin or file
	if output == "" || output == "-" {
		// Check if stdin is a terminal (would block)
		fi, statErr := os.Stdin.Stat()
		if statErr == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
			// Stdin is a terminal
			if output == "" {
				return nil, fmt.Errorf("--check without --output requires stdin input (use pipe or redirect)")
			}
			// output == "-" explicitly requested, but terminal - still error
			return nil, fmt.Errorf("--output - specified but stdin is a terminal (use pipe or redirect)")
		}

		// Read from stdin (pipe/file, safe even if empty)
		existing, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to read from stdin: %w", err)
		}
		return existing, nil
	}

	// Read from file (existing behavior)
	// #nosec G304 - user-controlled paths are expected for CLI tools
	existing, err := os.ReadFile(output)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to read output file: %w", err)
	}
	return existing, nil
}

func wrapPackError(err error) error {
	if err == nil {
		return nil
	}
	if errors.As(err, new(*pack.ReservedTagError)) || errors.As(err, new(*pack.JSONValueError)) || errors.As(err, new(*pack.JSONKeyError)) || errors.As(err, new(*pack.PreserveMergeError)) || errors.As(err, new(*pack.FolderKeyError)) {
		return err
	}
	return fmt.Errorf("pack error: %w", err)
}

// writeOutput writes the result to a file (atomically) or stdout.
func writeOutput(output string, result []byte) error {
	if output == "" || output == "-" {
		_, err := os.Stdout.Write(result)
		return err
	}

	dir := filepath.Dir(output)
	base := filepath.Base(output)

	tmp, err := os.CreateTemp(dir, base+".tmp.*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	ok := false
	defer func() {
		_ = tmp.Close() // Ignore error in defer - file may already be closed
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(result); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// #nosec G302 - 0644 is standard for config files, umask applies
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("failed to chmod temp file: %w", err)
	}

	if err := os.Rename(tmpPath, output); err != nil {
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	ok = true
	return nil
}
