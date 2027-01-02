package fyaml

import (
	"bytes"
	"context"
	"strings"

	"github.com/jksmth/fyaml/v2/internal/diff"
)

// CheckMismatchError is returned by Check when the packed output differs
// from the expected content.
type CheckMismatchError struct {
	// Diff is a unified diff from expected to the packed output, for
	// display. Its exact format may change.
	Diff string
}

func (e *CheckMismatchError) Error() string {
	return ErrCheckMismatch.Error()
}

// Unwrap returns ErrCheckMismatch so errors.Is(err, ErrCheckMismatch) succeeds.
func (e *CheckMismatchError) Unwrap() error {
	return ErrCheckMismatch
}

// Check packs opts the same way Pack does and reports whether expected
// matches the packed output.
//
// It returns nil when they match. When they differ it returns a
// *CheckMismatchError, which matches ErrCheckMismatch. Any other error
// means packing failed or ctx was canceled.
//
// Pack writes LF line endings. An empty expected is treated as the output
// of an empty pack: empty for YAML, "null\n" for JSON. Otherwise the
// comparison is exact bytes, so whitespace, line endings and a missing
// final newline are differences.
//
// Check does not read or write files.
func Check(ctx context.Context, opts PackOptions, expected []byte) error {
	packed, err := Pack(ctx, opts)
	if err != nil {
		return err
	}

	format := opts.Format
	if format == "" {
		format = FormatYAML
	}

	compared := expected
	if len(compared) == 0 && format == FormatJSON {
		compared = []byte("null\n")
	}

	if bytes.Equal(compared, packed) {
		return nil
	}
	return &CheckMismatchError{Diff: checkDiff(expected, packed)}
}

// checkDiff returns a unified diff from expected to packed.
// The leading "diff expected packed" line from diff.Diff is dropped so the
// result starts with "--- expected".
func checkDiff(expected, packed []byte) string {
	d := string(diff.Diff("expected", expected, "packed", packed))
	if i := strings.IndexByte(d, '\n'); i >= 0 {
		return d[i+1:]
	}
	return d
}
