package fyaml

import (
	"strings"
	"testing"
)

func TestUnifiedDiff_ChangedLine(t *testing.T) {
	got := unifiedDiff([]byte("a\nb\nc\n"), []byte("a\nx\nc\n"))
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
}

func TestUnifiedDiff_MissingFinalNewline(t *testing.T) {
	got := unifiedDiff([]byte("a\n"), []byte("a"))
	if !strings.Contains(got, "\\ No newline at end of file\n") {
		t.Errorf("diff should mark a missing final newline:\n%s", got)
	}
}

func TestUnifiedDiff_EmptyToContent(t *testing.T) {
	got := unifiedDiff(nil, []byte("key: value\n"))
	for _, want := range []string{"--- expected\n", "+++ packed\n", "+key: value\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("diff missing %q:\n%s", want, got)
		}
	}
}
