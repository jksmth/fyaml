package fyaml

import (
	"fmt"
	"strings"
	"testing"
)

func TestUnifiedDiff_ChangedLine(t *testing.T) {
	got := checkDiff([]byte("a\nb\nc\n"), []byte("a\nx\nc\n"))
	for _, want := range []string{
		"--- expected\n",
		"+++ packed\n",
		"@@ -1,3 +1,3 @@\n",
		" a\n",
		"-b\n",
		"+x\n",
		" c\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("diff missing %q:\n%s", want, got)
		}
	}
	if strings.HasPrefix(got, "diff ") {
		t.Errorf("diff should start with --- expected, got:\n%s", got)
	}
}

func TestUnifiedDiff_MissingFinalNewline(t *testing.T) {
	got := checkDiff([]byte("a\n"), []byte("a"))
	if !strings.Contains(got, "\\ No newline at end of file\n") {
		t.Errorf("diff should mark a missing final newline:\n%s", got)
	}
}

func TestUnifiedDiff_EmptyToContent(t *testing.T) {
	got := checkDiff(nil, []byte("key: value\n"))
	for _, want := range []string{"--- expected\n", "+++ packed\n", "+key: value\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("diff missing %q:\n%s", want, got)
		}
	}
}

func TestUnifiedDiff_LargeInput(t *testing.T) {
	const n = 20000
	var expected, packed strings.Builder
	expected.Grow(n * 12)
	packed.Grow(n * 12)
	edits := map[int]bool{100: true, 10000: true, 19900: true}
	for i := 0; i < n; i++ {
		fmt.Fprintf(&expected, "line %d\n", i)
		if edits[i] {
			fmt.Fprintf(&packed, "changed %d\n", i)
		} else {
			fmt.Fprintf(&packed, "line %d\n", i)
		}
	}

	got := checkDiff([]byte(expected.String()), []byte(packed.String()))
	if got == "" {
		t.Fatal("large input should produce a diff")
	}
	if !strings.HasPrefix(got, "--- expected\n") {
		t.Errorf("diff should start with --- expected, got prefix %q", got[:min(40, len(got))])
	}
	for _, want := range []string{
		"-line 100\n",
		"+changed 100\n",
		"-line 10000\n",
		"+changed 10000\n",
		"-line 19900\n",
		"+changed 19900\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("diff missing %q", want)
		}
	}
}
