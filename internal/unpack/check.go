package unpack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jksmth/fyaml/v2/internal/pack"
)

func selfCheckUnpack(ctx context.Context, ext string, data []byte, rendered map[string][]byte, plan *unpackPlan, opts Options) error {
	tmp, err := os.MkdirTemp("", "fyaml-unpack-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if err := writeFiles(tmp, rendered); err != nil {
		return err
	}
	if afterTempWrite != nil {
		afterTempWrite(tmp)
	}

	expectedDir, err := os.MkdirTemp("", "fyaml-unpack-expected-*")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(expectedDir) }()
	// #nosec G703 -- expectedDir is a fresh temp directory created above
	if err := os.WriteFile(filepath.Join(expectedDir, "@"+ext), data, 0o600); err != nil {
		return err
	}

	packOpts := packBackOptions(plan, opts)
	packOpts.Dir = tmp
	expectedOpts := packOpts
	expectedOpts.Dir = expectedDir
	if err := comparePacked(ctx, packOpts, expectedOpts, plan); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("context canceled: %w", ctxErr)
		}
		return fmt.Errorf("%w: %w", ErrUnpackSelfCheck, err)
	}
	return nil
}

// comparePacked packs the planned tree and the input in both modes and compares
// the bytes. Preserve mode covers comments, styles, and order. Canonical mode
// covers values: it expands aliases, so it shows an alias that now reads a
// different anchor of the same name.
func comparePacked(ctx context.Context, planned, input PackRequest, plan *unpackPlan) error {
	got, want, err := packBoth(ctx, planned, input)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		if len(plan.reordered) > 0 {
			if want, err = dumpPreserve(plan.reorderedRoot); err != nil {
				return err
			}
		}
		if !bytes.Equal(got, want) {
			if err := compareMovedComments(got, want); err != nil {
				return err
			}
		}
	}
	planned.Mode, input.Mode = "canonical", "canonical"
	got, want, err = packBoth(ctx, planned, input)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return newPackedDiff(got, want)
	}
	return nil
}

// compareMovedComments accepts a trailing comment that came back at another
// indentation. Pack does that to its own output, because it drops the blank line
// that tied the comment to an outer key. So pack both sides once more, and check
// that no line was lost on the way.
func compareMovedComments(got, want []byte) error {
	gotAgain, err := redump(got)
	if err != nil {
		return err
	}
	wantAgain, err := redump(want)
	if err != nil {
		return err
	}
	if !sameLines(got, want) || !bytes.Equal(gotAgain, wantAgain) {
		return newPackedDiff(got, want)
	}
	return nil
}

func packBoth(ctx context.Context, planned, input PackRequest) (got, want []byte, err error) {
	if got, err = packForSelfCheck(ctx, planned); err != nil {
		return nil, nil, fmt.Errorf("packing the planned tree in %s mode: %w", planned.Mode, err)
	}
	if want, err = packForSelfCheck(ctx, input); err != nil {
		return nil, nil, fmt.Errorf("packing the input in %s mode: %w", input.Mode, err)
	}
	return got, want, nil
}

func packForSelfCheck(ctx context.Context, req PackRequest) ([]byte, error) {
	return pack.Run(ctx, pack.Request{
		Dir:         req.Dir,
		Format:      "yaml",
		Mode:        req.Mode,
		Merge:       "shallow",
		Includes:    !req.IncludesOff,
		YAMLVersion: req.YAMLVersion,
		Anchors:     "global",
		Indent:      2,
		IndentLists: "off",
		Quote:       "single",
		Logger:      nil,
	})
}

// packedDiffError is the first line where the planned tree packs differently.
type packedDiffError struct {
	line      int
	got, want string
}

func (e packedDiffError) Error() string {
	return fmt.Sprintf("first differing line %d:\n  packed: %s\n  expected: %s", e.line, e.got, e.want)
}

func newPackedDiff(got, want []byte) error {
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	i := 0
	for i < len(g) && i < len(w) && g[i] == w[i] {
		i++
	}
	diff := packedDiffError{line: i + 1}
	if i < len(g) {
		diff.got = g[i]
	}
	if i < len(w) {
		diff.want = w[i]
	}
	return diff
}
