package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"strings"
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
	return &CheckMismatchError{Diff: unifiedDiff(expected, packed)}
}

const diffContext = 3

type diffLine struct {
	text      string
	noNewline bool
}

func (l diffLine) equal(other diffLine) bool {
	return l.text == other.text && l.noNewline == other.noNewline
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	line diffLine
}

// unifiedDiff returns a unified diff from expected to packed.
func unifiedDiff(expected, packed []byte) string {
	a := splitDiffLines(expected)
	b := splitDiffLines(packed)
	ops := diffOps(a, b)
	hunks := diffHunks(ops)
	if len(hunks) == 0 {
		return ""
	}

	var buf strings.Builder
	buf.WriteString("--- expected\n")
	buf.WriteString("+++ packed\n")
	for _, h := range hunks {
		buf.WriteString(formatHunkHeader(h))
		for _, op := range h.ops {
			buf.WriteByte(op.kind)
			buf.WriteString(op.line.text)
			buf.WriteByte('\n')
			if op.line.noNewline {
				buf.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return buf.String()
}

func splitDiffLines(b []byte) []diffLine {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	endsWithNL := strings.HasSuffix(s, "\n")
	if endsWithNL {
		s = s[:len(s)-1]
	}
	parts := strings.Split(s, "\n")
	lines := make([]diffLine, len(parts))
	for i, p := range parts {
		lines[i] = diffLine{text: p}
	}
	if !endsWithNL {
		lines[len(lines)-1].noNewline = true
	}
	return lines
}

func diffOps(a, b []diffLine) []diffOp {
	n, m := len(a), len(b)
	// lcs[i][j] is the LCS length of a[i:] and b[j:].
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i].equal(b[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	ops := make([]diffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i].equal(b[j]):
			ops = append(ops, diffOp{kind: ' ', line: a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, diffOp{kind: '-', line: a[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', line: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: '-', line: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: '+', line: b[j]})
	}
	return ops
}

type diffHunk struct {
	ops      []diffOp
	oldStart int
	oldCount int
	newStart int
	newCount int
}

func diffHunks(ops []diffOp) []diffHunk {
	changed := make([]bool, len(ops))
	any := false
	for i, op := range ops {
		if op.kind != ' ' {
			changed[i] = true
			any = true
		}
	}
	if !any {
		return nil
	}

	include := make([]bool, len(ops))
	for i, c := range changed {
		if !c {
			continue
		}
		start := i - diffContext
		if start < 0 {
			start = 0
		}
		end := i + diffContext
		if end >= len(ops) {
			end = len(ops) - 1
		}
		for j := start; j <= end; j++ {
			include[j] = true
		}
	}

	var hunks []diffHunk
	oldLine, newLine := 1, 1
	i := 0
	for i < len(ops) {
		if !include[i] {
			if ops[i].kind != '+' {
				oldLine++
			}
			if ops[i].kind != '-' {
				newLine++
			}
			i++
			continue
		}
		h := diffHunk{oldStart: oldLine, newStart: newLine}
		for i < len(ops) && include[i] {
			op := ops[i]
			h.ops = append(h.ops, op)
			switch op.kind {
			case ' ':
				h.oldCount++
				h.newCount++
				oldLine++
				newLine++
			case '-':
				h.oldCount++
				oldLine++
			case '+':
				h.newCount++
				newLine++
			}
			i++
		}
		if h.oldCount == 0 {
			h.oldStart = 0
		}
		if h.newCount == 0 {
			h.newStart = 0
		}
		hunks = append(hunks, h)
	}
	return hunks
}

func formatHunkHeader(h diffHunk) string {
	return fmt.Sprintf("@@ -%s +%s @@\n", formatHunkRange(h.oldStart, h.oldCount), formatHunkRange(h.newStart, h.newCount))
}

func formatHunkRange(start, count int) string {
	if count == 1 {
		return fmt.Sprintf("%d", start)
	}
	return fmt.Sprintf("%d,%d", start, count)
}
