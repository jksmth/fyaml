package fyaml_test

import (
	"context"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_FolderAndFileValueClash(t *testing.T) {
	repro := map[string]string{
		"@a.yml":    "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	}
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`

	for _, opts := range []fyaml.PackOptions{
		{Mode: fyaml.ModeCanonical, Format: fyaml.FormatYAML},
		{Mode: fyaml.ModePreserve, Format: fyaml.FormatYAML},
		{Mode: fyaml.ModeCanonical, Format: fyaml.FormatJSON},
		{Mode: fyaml.ModePreserve, Format: fyaml.FormatJSON},
	} {
		dir := createTestDir(t, repro)
		opts.Dir = dir
		_, err := fyaml.Pack(context.Background(), opts)
		if err == nil || err.Error() != want {
			t.Errorf("%+v: error = %v, want %s", opts, err, want)
		}
	}
}

func TestPack_FolderAndFileListClash(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":    "foo:\n  - 1\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func TestPack_FolderAndMapStillMerge(t *testing.T) {
	files := map[string]string{
		"@a.yml":    "foo:\n  from_file: 1\n",
		"foo/x.yml": "from_dir: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"foo:\n  from_file: 1\n  x:\n    from_dir: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"foo:\n  from_file: 1\n  x:\n    from_dir: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"{\n  \"foo\": {\n    \"from_file\": 1,\n    \"x\": {\n      \"from_dir\": 2\n    }\n  }\n}")
}

func TestPack_FileAndFolderWithSameNameStillMerge(t *testing.T) {
	files := map[string]string{
		"entities/foo.yml":   "a: 1\n",
		"entities/foo/x.yml": "y: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"entities:\n  foo:\n    a: 1\n    x:\n      y: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"entities:\n  foo:\n    x:\n      y: 2\n    a: 1\n")
}

func TestPack_FileVsFileLastWinsUnchanged(t *testing.T) {
	files := map[string]string{
		"@a.yml": "foo: 1\n",
		"@b.yml": "foo: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "foo: 2\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false), "foo: 2\n")
}

func TestPack_FolderClashFromAtDirAndRootFile(t *testing.T) {
	atDir := createTestDir(t, map[string]string{
		"@g/@a.yml": "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: atDir})
	want := `key "foo" at @g/@a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("@ directory error = %v, want %s", err, want)
	}

	rootAfter := createTestDir(t, map[string]string{
		"foo/x.yml": "y: 2\n",
		"z.yml":     "foo: 1\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: rootAfter, Mode: fyaml.ModePreserve})
	want = `key "foo" at z.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("root file error = %v, want %s", err, want)
	}

	nested := createTestDir(t, map[string]string{
		"dir/@a.yml":    "foo: 1\n",
		"dir/foo/x.yml": "y: 2\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: nested})
	want = `key "foo" at dir/@a.yml:1:1 is a value, but folder dir/foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("nested error = %v, want %s", err, want)
	}
}

func TestPack_FolderClashAliasAndNull(t *testing.T) {
	alias := createTestDir(t, map[string]string{
		"@a.yml":    "v: &v 1\nfoo: *v\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: alias, Mode: fyaml.ModePreserve, Anchors: fyaml.AnchorsGlobal})
	want := `key "foo" at @a.yml:2:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("alias error = %v, want %s", err, want)
	}

	nullDir := createTestDir(t, map[string]string{
		"@a.yml":    "foo: null\n",
		"foo/x.yml": "y: 2\n",
	})
	_, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: nullDir})
	want = `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Fatalf("null error = %v, want %s", err, want)
	}
}

func TestPack_FolderAndAliasMapStillMerge(t *testing.T) {
	files := map[string]string{
		"@a.yml":    "v: &v {a: 1}\nfoo: *v\n",
		"foo/x.yml": "y: 2\n",
	}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, true),
		"foo:\n  a: 1\n  x:\n    y: 2\nv:\n  a: 1\n")
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, true),
		"v: &v {a: 1}\nfoo: {a: 1, x: {y: 2}}\n")
	got := packFiles(t, files, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, true)
	assertPack(t, got, "{\n  \"foo\": {\n    \"a\": 1,\n    \"x\": {\n      \"y\": 2\n    }\n  },\n  \"v\": {\n    \"a\": 1\n  }\n}")
}
