package fyaml

import (
	"context"
	"strings"
	"testing"
)

func TestPack_CanonicalKeepsEveryDocumentMerge(t *testing.T) {
	files := map[string]string{
		"m.yml": "<<: {a: 1}\nc: 3\n---\n<<: {b: 2}\nd: 4\n",
	}
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, canonical, "a: 1\nb: 2\nc: 3\nd: 4\n")

	jsonOut := packFiles(t, files, FormatJSON, ModeCanonical, MergeShallow, false, false)
	assertPack(t, jsonOut, "{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n  \"d\": 4\n}")

	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "<<: [{b: 2}, {a: 1}]\nc: 3\nd: 4\n")
	assertPack(t, packResolvedPreserve(t, preserve), canonical)

	jsonPreserve := packFiles(t, files, FormatJSON, ModePreserve, MergeShallow, false, false)
	assertPack(t, jsonPreserve, jsonOut)
}

func TestPack_CanonicalDocumentMergeThreeDocuments(t *testing.T) {
	files := map[string]string{
		"m.yml": "<<: {a: 1}\nw: 1\n---\n<<: {b: 2}\nx: 2\n---\n<<: {c: 3}\ny: 3\n",
	}
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, canonical, "a: 1\nb: 2\nc: 3\nw: 1\nx: 2\ny: 3\n")
	assertPack(t, packFiles(t, files, FormatJSON, ModeCanonical, MergeShallow, false, false),
		"{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3,\n  \"w\": 1,\n  \"x\": 2,\n  \"y\": 3\n}")

	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "<<: [{c: 3}, {b: 2}, {a: 1}]\nw: 1\nx: 2\ny: 3\n")
}

func TestPack_CanonicalDocumentMergeLaterWins(t *testing.T) {
	laterExplicit := map[string]string{
		"m.yml": "<<: {b: one}\nc: 3\n---\nb: two\nd: 4\n",
	}
	assertPack(t, packFiles(t, laterExplicit, FormatYAML, ModeCanonical, MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
	assertPack(t, packFiles(t, laterExplicit, FormatYAML, ModePreserve, MergeShallow, false, false),
		"<<: {b: one}\nc: 3\nb: two\nd: 4\n")

	laterMerge := map[string]string{
		"m.yml": "b: one\nc: 3\n---\n<<: {b: two}\nd: 4\n",
	}
	assertPack(t, packFiles(t, laterMerge, FormatYAML, ModeCanonical, MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
	assertPack(t, packFiles(t, laterMerge, FormatJSON, ModeCanonical, MergeShallow, false, false),
		"{\n  \"b\": \"two\",\n  \"c\": 3,\n  \"d\": 4\n}")

	twoFiles := map[string]string{
		"@one.yml": "b: one\nc: 3\n",
		"@two.yml": "<<: {b: two}\nd: 4\n",
	}
	assertPack(t, packFiles(t, twoFiles, FormatYAML, ModeCanonical, MergeShallow, false, false),
		"b: two\nc: 3\nd: 4\n")
}

func TestPack_CanonicalDocumentMergeWarningsAndAliases(t *testing.T) {
	_, warned := packWarnings(t, PackOptions{
		Dir: createTestDir(t, map[string]string{
			"m.yml": "<<: !T {a: 1}\nc: 3\n---\n<<: !U {b: 2}\nd: 4\n",
		}),
	})
	want := []string{
		"!T at m.yml:1:5 was dropped because << copies only the entries of a map",
		"!U at m.yml:4:5 was dropped because << copies only the entries of a map",
	}
	if got := strings.Join(warned, "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("warnings:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}

	aliases := map[string]string{
		"m.yml": "x: &x {a: 1}\n---\n<<: *x\nb: 2\n",
	}
	assertPack(t, packFiles(t, aliases, FormatYAML, ModeCanonical, MergeShallow, false, true),
		"a: 1\nb: 2\nx:\n  a: 1\n")

	dir := createTestDir(t, aliases)
	_, err := Pack(context.Background(), PackOptions{Dir: dir, Anchors: AnchorsDocument})
	if err == nil || !strings.Contains(err.Error(), `unknown anchor "x" in m.yml:3:5: it is defined in an earlier document of the same file (m.yml:1:4); use --anchors file`) {
		t.Fatalf("alias scope changed without shared anchors: %v", err)
	}
}
