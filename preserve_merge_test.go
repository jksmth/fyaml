package fyaml

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPack_PreserveKeepsEveryMerge(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {a: 1}\nc: 3\n",
		"m/@two.yml": "<<: {b: 2}\nd: 4\n",
	}
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	wantPreserve := "m:\n  <<: [{b: 2}, {a: 1}]\n  c: 3\n  d: 4\n"
	assertPack(t, preserve, wantPreserve)
	assertPack(t, canonical, "m:\n  a: 1\n  b: 2\n  c: 3\n  d: 4\n")
	assertPack(t, packResolvedPreserve(t, preserve), canonical)

	jsonCanonical := packFiles(t, files, FormatJSON, ModeCanonical, MergeShallow, false, false)
	jsonPreserve := packFiles(t, files, FormatJSON, ModePreserve, MergeShallow, false, false)
	assertPack(t, jsonPreserve, jsonCanonical)
}

func TestPack_PreserveMergeAliases(t *testing.T) {
	files := map[string]string{
		"@defs.yml":  "one: &one {a: 1}\ntwo: &two {b: 2}\n",
		"m/@one.yml": "<<: *one\nc: 3\n",
		"m/@two.yml": "<<: *two\nd: 4\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, true)
	if !strings.Contains(preserve, "<<: [*two, *one]") {
		t.Fatalf("preserve should keep both aliases in later-first order:\n%s", preserve)
	}
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, true)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeFlattensList(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: [{a: 1}, {b: 2}]\nc: 3\n",
		"m/@two.yml": "<<: {d: 4}\ne: 5\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: [{d: 4}, {a: 1}, {b: 2}]\n  c: 3\n  e: 5\n")
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeThreeFiles(t *testing.T) {
	files := map[string]string{
		"m/@a.yml": "<<: {a: 1}\nw: 1\n",
		"m/@b.yml": "<<: {b: 2}\nx: 2\n",
		"m/@c.yml": "<<: {c: 3}\ny: 3\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: [{c: 3}, {b: 2}, {a: 1}]\n  w: 1\n  x: 2\n  y: 3\n")
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveSingleMergeUnchanged(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {a: 1}\nc: 3\n",
		"m/@two.yml": "d: 4\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: {a: 1}\n  c: 3\n  d: 4\n")
}

func TestPack_PreserveMergeConflict(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: two}\nd: 4\n",
	})
	_, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModePreserve})
	want := `key "b" merged by << at m/@two.yml:1:1 cannot override the key written at m/@one.yml:1:1 in preserve mode; use canonical mode`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}

	canonical, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	assertPack(t, string(canonical), "m:\n  b: two\n  c: 3\n  d: 4\n")
}

func TestPack_PreserveMergeReverseNoError(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "<<: {b: one}\nc: 3\n",
		"m/@two.yml": "b: two\nd: 4\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	assertPack(t, preserve, "m:\n  <<: {b: one}\n  c: 3\n  b: two\n  d: 4\n")
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeLaterExplicitNoError(t *testing.T) {
	files := map[string]string{
		"m/@a.yml": "b: one\nc: 3\n",
		"m/@b.yml": "<<: {b: two}\nd: 4\n",
		"m/@c.yml": "b: three\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func TestPack_PreserveMergeSameValueNoError(t *testing.T) {
	files := map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: one}\nd: 4\n",
	}
	preserve := packFiles(t, files, FormatYAML, ModePreserve, MergeShallow, false, false)
	canonical := packFiles(t, files, FormatYAML, ModeCanonical, MergeShallow, false, false)
	assertPack(t, packResolvedPreserve(t, preserve), canonical)
}

func packResolvedPreserve(t *testing.T, preserve string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "packed.yml")
	if err := os.WriteFile(path, []byte(preserve), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModeCanonical, Anchors: AnchorsGlobal})
	if err != nil {
		t.Fatalf("canonical pack of preserve output: %v", err)
	}
	return string(got)
}
