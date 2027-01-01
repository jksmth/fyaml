package fyaml

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUnpackInput(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func unpackTo(t *testing.T, file, dest string, opts UnpackOptions) *UnpackResult {
	t.Helper()
	opts.File = file
	opts.Dir = dest
	result, err := Unpack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	return result
}

func packPreserve(t *testing.T, dir string) []byte {
	t.Helper()
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModePreserve, Includes: IncludesOff})
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	return got
}

func preserveRender(t *testing.T, file string) []byte {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	ext := filepath.Ext(file)
	if err := os.WriteFile(filepath.Join(dir, "@"+ext), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return packPreserve(t, dir)
}

func TestUnpack_GoldenRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		split []string
	}{
		{name: "actions split jobs", file: "testdata/unpack/actions.yml", split: []string{"jobs"}},
		{name: "commented actions", file: "testdata/unpack/actions-commented.yml", split: []string{"jobs"}},
		{name: "helm default", file: "testdata/unpack/helm.yml"},
		{name: "prometheus groups list", file: "testdata/unpack/prometheus.yml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "out")
			result := unpackTo(t, tt.file, dest, UnpackOptions{Split: tt.split})
			got := packPreserve(t, dest)
			want := preserveRender(t, tt.file)
			if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
				t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
			}
		})
	}
}

func TestUnpack_ActionsSummaryAndReorder(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, "testdata/unpack/actions.yml", dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "split jobs into") {
		t.Errorf("summary missing split:\n%s", result.Summary())
	}
	if !strings.Contains(result.Summary(), "jobs: keys will be packed in file name order") {
		t.Errorf("summary missing reorder:\n%s", result.Summary())
	}
	if !strings.Contains(result.Summary(), "-m preserve") {
		t.Errorf("summary missing pack flags:\n%s", result.Summary())
	}
	if strings.Contains(result.Summary(), "enable-anchors") {
		t.Errorf("summary should not ask for --enable-anchors:\n%s", result.Summary())
	}
	for _, name := range []string{"jobs/build.yml", "jobs/lint.yml", "jobs/test.yml", "@.yml"} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestUnpack_CommentedActionsKeepsCommentedJob(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, "testdata/unpack/actions-commented.yml", dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "kept jobs.lint: has a comment that a folder can't hold") {
		t.Errorf("summary missing comment stay:\n%s", result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "lint.yml")); err == nil {
		t.Fatal("commented lint job should stay in the parent @ file")
	}
	body, err := os.ReadFile(filepath.Join(dest, "jobs", "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "# lint job") {
		t.Errorf("jobs/@.yml lost the lint comment:\n%s", body)
	}
	testBody, err := os.ReadFile(filepath.Join(dest, "jobs", "test.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(testBody), "# inside the job") {
		t.Errorf("deeper comment should survive in test.yml:\n%s", testBody)
	}
}

func TestUnpack_HelmMixedChildren(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, "testdata/unpack/helm.yml", dest, UnpackOptions{})
	if !strings.Contains(result.Summary(), "kept ingress.enabled: scalar") {
		t.Errorf("summary:\n%s", result.Summary())
	}
	if !strings.Contains(result.Summary(), "kept ingress.hosts: list") {
		t.Errorf("summary:\n%s", result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "ingress", "annotations.yml")); err != nil {
		t.Errorf("annotations should split: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "image.yml")); err == nil {
		t.Fatal("root files merge, so image must not be written as image.yml")
	}
}

func TestUnpack_PrometheusListStays(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, "testdata/unpack/prometheus.yml", dest, UnpackOptions{})
	if !strings.Contains(result.Summary(), "kept groups: list") {
		t.Errorf("summary:\n%s", result.Summary())
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "@.yml" {
		t.Errorf("want a single @.yml, got %v", entries)
	}
}

func TestUnpack_AnchorsAndCrossFileAliases(t *testing.T) {
	file := writeUnpackInput(t, "ci.yml", `permissions: &default_permissions
  contents: read
jobs:
  lint:
    permissions: *default_permissions
  build:
    permissions: *default_permissions
`)
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if strings.Contains(result.Summary(), "enable-anchors") {
		t.Errorf("did not expect --enable-anchors:\n%s", result.Summary())
	}
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "*default_permissions") {
		t.Errorf("packed output lost alias:\n%s", got)
	}
	want := preserveRender(t, file)
	if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
		t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
	}
}

func TestUnpack_DottedAndUnsafeKeys(t *testing.T) {
	file := writeUnpackInput(t, "cfg.yml", `config:
  app.yaml:
    server:
      port: 80
    debug: true
  other:
    b: 2
jobs:
  "a/b":
    x: 1
  ok:
    y: 2
  "@x":
    z: 3
  "":
    e: 4
`)
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{`config["app.yaml"]`, "jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "config", "app.yaml", "server.yml")); err != nil {
		t.Errorf("dotted key should become a folder: %v\n%s", err, result.Summary())
	}
	if !strings.Contains(result.Summary(), "unsafe file name") {
		t.Errorf("summary:\n%s", result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "ok.yml")); err != nil {
		t.Errorf("safe job missing: %v", err)
	}
}

func TestUnpack_CaseCollision(t *testing.T) {
	file := writeUnpackInput(t, "case.yml", `jobs:
  Foo:
    a: 1
  foo:
    b: 2
  bar:
    c: 3
`)
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "case-insensitive collision") {
		t.Errorf("summary:\n%s", result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "Foo.yml")); err == nil {
		t.Fatal("Foo.yml should not be written")
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "bar.yml")); err != nil {
		t.Errorf("bar.yml missing: %v", err)
	}
}

func TestUnpack_DestForceAndDryRun(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("error = %v, want ErrDestinationNotEmpty", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "@.yml")); err == nil {
		t.Fatal("unpack wrote into a non-empty dest without --force")
	}

	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, DryRun: true, Split: []string{"jobs"}})
	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("dry-run on a non-empty dest: %v, want ErrDestinationNotEmpty", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs")); err == nil {
		t.Fatal("dry-run wrote files")
	}
	emptyDest := filepath.Join(t.TempDir(), "dry")
	result, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: emptyDest, DryRun: true, Split: []string{"jobs"}})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if result.Tree() == "" || result.Summary() == "" {
		t.Fatal("dry-run should return tree and summary")
	}
	if _, err := os.Stat(emptyDest); err == nil {
		t.Fatal("dry-run wrote files")
	}

	if err := os.MkdirAll(filepath.Join(dest, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "jobs", "build.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	forced, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Force: true, Split: []string{"jobs"}})
	if err != nil {
		t.Fatalf("force: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build.yml")); err != nil {
		t.Errorf("force did not write: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "keep.txt")); err != nil {
		t.Errorf("force deleted an existing file: %v", err)
	}
	if len(forced.Overwritten) != 1 || forced.Overwritten[0] != "jobs/build.yml" {
		t.Errorf("Overwritten = %v, want [jobs/build.yml]", forced.Overwritten)
	}
	if !strings.Contains(forced.Summary(), "overwrote jobs/build.yml") {
		t.Errorf("summary missing overwrite:\n%s", forced.Summary())
	}
}

func TestUnpack_Errors(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		file    string
		body    string
		split   []string
		wantErr error
		substr  string
	}{
		{name: "json", file: "a.json", body: `{"a":1}`, wantErr: ErrUnpackUnsupportedInput, substr: "JSON input is not supported"},
		{name: "multi", file: "a.yml", body: "a: 1\n---\nb: 2\n", wantErr: ErrUnpackUnsupportedInput, substr: "multi-document input is not supported"},
		{name: "empty", file: "empty.yml", body: "", wantErr: ErrUnpackUnsupportedInput, substr: "it is empty"},
		{name: "unmatched", file: "a.yml", body: "a: 1\n", split: []string{"jobs"}, wantErr: ErrSplitPathUnmatched, substr: "jobs did not match any key"},
		{name: "list split", file: "a.yml", body: "groups: []\n", split: []string{"groups[name]"}, wantErr: ErrListSplitUnsupported, substr: "list splitting is not supported yet"},
		{name: "items", file: "a.yml", body: "items: []\n", split: []string{"items[]"}, wantErr: ErrListSplitUnsupported, substr: "#137"},
		{name: "bad path", file: "a.yml", body: "a: 1\n", split: []string{"jobs."}, wantErr: ErrInvalidSplitPath, substr: "invalid split path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(dir, tt.name+"-"+tt.file)
			if err := os.WriteFile(file, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Unpack(context.Background(), UnpackOptions{
				File:  file,
				Dir:   filepath.Join(dir, tt.name+"-out"),
				Split: tt.split,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.substr) {
				t.Errorf("error %q missing %q", err, tt.substr)
			}
		})
	}

	_, err := Unpack(context.Background(), UnpackOptions{Dir: dir})
	if !errors.Is(err, ErrFileRequired) {
		t.Errorf("missing file: %v", err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: writeUnpackInput(t, "b.yml", "a: 1\n")})
	if !errors.Is(err, ErrDirectoryRequired) {
		t.Errorf("missing dir: %v", err)
	}
}

func TestUnpack_TopLevelListOrScalar(t *testing.T) {
	tests := []struct {
		name string
		file string
		body string
		want string
	}{
		{name: "list", file: "list.yml", body: "- a\n- b\n", want: "the top level is a list, and fyaml folders need a map at the top"},
		{name: "scalar", file: "scalar.yml", body: "hello\n", want: "the top level is a scalar, and fyaml folders need a map at the top"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := writeUnpackInput(t, tt.file, tt.body)
			dest := filepath.Join(t.TempDir(), "out")
			_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest})
			if err == nil {
				t.Fatal("top-level list or scalar should fail")
			}
			want := fmt.Sprintf("cannot unpack %s: %s", file, tt.want)
			if err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if !errors.Is(err, ErrUnpackUnsupportedInput) {
				t.Errorf("error = %v, want ErrUnpackUnsupportedInput", err)
			}
			if _, statErr := os.Stat(dest); statErr == nil {
				t.Fatal("top-level list or scalar wrote the destination")
			}
		})
	}
}

func TestUnpack_DerivedKeyStayReasons(t *testing.T) {
	file := writeUnpackInput(t, "keys.yml", `jobs:
  "quoted":
    x: 1
  on:
    y: 2
  !!str tagged:
    z: 3
  ok:
    w: 4
`)
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	for _, want := range []string{
		"kept jobs.quoted: its quoting can't be kept in a file name",
		"kept jobs.on: a file name would quote this key",
		"kept jobs.tagged: its tag can't be kept in a file name",
	} {
		if !strings.Contains(result.Summary(), want) {
			t.Errorf("summary missing %q:\n%s", want, result.Summary())
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "ok.yml")); err != nil {
		t.Errorf("plain key should split: %v\n%s", err, result.Summary())
	}
	body, err := os.ReadFile(filepath.Join(dest, "jobs", "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"quoted"`, "on:", "!!str tagged"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("jobs/@.yml missing %q:\n%s", want, body)
		}
	}
}

func TestUnpack_EmptyAndFlowMapsStay(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		split   []string
		want    []string
		parent  string
		present []string
	}{
		{
			name:    "empty map",
			body:    "a:\n  e: {}\n  g:\n    y: 2\n",
			split:   []string{"a"},
			want:    []string{"kept a.e: empty map"},
			parent:  filepath.Join("a", "@.yml"),
			present: []string{"e: {}"},
		},
		{
			name:    "flow map file",
			body:    "a:\n  f: {x: 1}\n  g:\n    y: 2\n",
			split:   []string{"a"},
			want:    []string{"kept a.f: flow style can't be kept in a file"},
			parent:  filepath.Join("a", "@.yml"),
			present: []string{"f: {x: 1}"},
		},
		{
			name:    "explicit !!map file",
			body:    "a:\n  t: !!map\n    x: 1\n  g:\n    y: 2\n",
			split:   []string{"a"},
			want:    []string{"kept a.t: a !!map tag can't be kept in a file"},
			parent:  filepath.Join("a", "@.yml"),
			present: []string{"t: !!map"},
		},
		{
			name:    "flow parent folder",
			body:    "a: {e: {x: 1}, g: {y: 2}}\nb:\n  z: 3\n",
			split:   []string{"a", "b"},
			want:    []string{"kept a: flow style can't be kept in a folder"},
			parent:  "@.yml",
			present: []string{"a: {e: {x: 1}, g: {y: 2}}"},
		},
		{
			name:    "tagged parent folder",
			body:    "a: !MyMap\n  e:\n    x: 1\n  g:\n    y: 2\nb:\n  z: 3\n",
			split:   []string{"a", "b"},
			want:    []string{"kept a: its tag can't be kept in a folder"},
			parent:  "@.yml",
			present: []string{"a: !MyMap"},
		},
		{
			name:    "flow folder child",
			body:    "a:\n  e: {inner: {x: 1}}\n  g:\n    y: 2\n",
			split:   []string{"a.*"},
			want:    []string{"kept a.e: flow style can't be kept in a folder"},
			parent:  filepath.Join("a", "@.yml"),
			present: []string{"e: {inner: {x: 1}}"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := writeUnpackInput(t, "in.yml", tt.body)
			dest := filepath.Join(t.TempDir(), "out")
			result := unpackTo(t, file, dest, UnpackOptions{Split: tt.split})
			for _, want := range tt.want {
				if !strings.Contains(result.Summary(), want) {
					t.Errorf("summary missing %q:\n%s", want, result.Summary())
				}
			}
			body, err := os.ReadFile(filepath.Join(dest, tt.parent))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.present {
				if !strings.Contains(string(body), want) {
					t.Errorf("%s missing %q:\n%s", tt.parent, want, body)
				}
			}
			got := packPreserve(t, dest)
			want := preserveRender(t, file)
			if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
				t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
			}
		})
	}
}

func TestUnpack_CustomTagMapFileStillSplits(t *testing.T) {
	file := writeUnpackInput(t, "in.yml", "a:\n  t: !MyMap\n    x: 1\n  g:\n    y: 2\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"a"}})
	if _, err := os.Stat(filepath.Join(dest, "a", "t.yml")); err != nil {
		t.Fatalf("custom-tagged map should become a file: %v\n%s", err, result.Summary())
	}
	got := packPreserve(t, dest)
	want := preserveRender(t, file)
	if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
		t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
	}
}

func TestUnpack_SelfCheckFailureHook(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	dest := filepath.Join(t.TempDir(), "out")
	unpackAfterTempWrite = func(tempDir string) {
		_ = os.WriteFile(filepath.Join(tempDir, "jobs", "build.yml"), []byte("x: 99\n"), 0o600)
	}
	t.Cleanup(func() { unpackAfterTempWrite = nil })
	_, err := Unpack(context.Background(), UnpackOptions{
		File:  file,
		Dir:   dest,
		Split: []string{"jobs"},
	})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("error = %v, want ErrUnpackSelfCheck", err)
	}
	if !strings.Contains(err.Error(), "first differing line") {
		t.Errorf("error should name the first differing line: %v", err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("self-check failure wrote the destination")
	}
}

func TestUnpack_FolderKeyClashCannotTrigger(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "foo: 1\nbar:\n  x: 1\n")
	dest := filepath.Join(t.TempDir(), "out")
	unpackTo(t, file, dest, UnpackOptions{})
	if _, err := Pack(context.Background(), PackOptions{Dir: dest, Mode: ModePreserve}); err != nil {
		t.Fatalf("unpack output should pack: %v", err)
	}
}

func TestUnpack_NonStringKeyStays(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  true:\n    x: 1\n  ok:\n    y: 2\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "non-string key") {
		t.Errorf("summary:\n%s", result.Summary())
	}
}

func TestUnpack_GoldenSummaries(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		split  []string
		golden string
	}{
		{name: "actions", file: "testdata/unpack/actions.yml", split: []string{"jobs"}, golden: "testdata/unpack/golden/actions.summary"},
		{name: "helm", file: "testdata/unpack/helm.yml", golden: "testdata/unpack/golden/helm.summary"},
		{name: "compose", file: "testdata/unpack/compose.yml", split: []string{"services.*.environment"}, golden: "testdata/unpack/golden/compose.summary"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Unpack(context.Background(), UnpackOptions{
				File:   tt.file,
				Dir:    "out",
				Split:  tt.split,
				DryRun: true,
			})
			if err != nil {
				t.Fatalf("Unpack: %v", err)
			}
			want, err := os.ReadFile(tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			if result.Summary() != string(want) {
				t.Fatalf("summary mismatch\ngot:\n%s\nwant:\n%s", result.Summary(), want)
			}
		})
	}
}

func TestUnpack_StructuredResult(t *testing.T) {
	result, err := Unpack(context.Background(), UnpackOptions{
		File:   "testdata/unpack/actions.yml",
		Dir:    "out",
		Split:  []string{"jobs"},
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if len(result.Splits) != 1 || result.Splits[0].Path != "jobs" || result.Splits[0].Kind != UnpackSplitMap {
		t.Fatalf("Splits = %#v", result.Splits)
	}
	if strings.Join(result.Splits[0].Files, ",") != "jobs/build.yml,jobs/lint.yml,jobs/test.yml" {
		t.Errorf("split files = %v", result.Splits[0].Files)
	}
	wantKept := map[string]UnpackReason{
		"name":        UnpackReasonNotSelected,
		"on":          UnpackReasonNotSelected,
		"permissions": UnpackReasonNotSelected,
	}
	if len(result.Kept) != len(wantKept) {
		t.Fatalf("Kept = %#v", result.Kept)
	}
	for _, k := range result.Kept {
		if wantKept[k.Path] != k.Reason {
			t.Errorf("kept %s reason = %q, want %q", k.Path, k.Reason, wantKept[k.Path])
		}
		if k.Message == "" {
			t.Errorf("kept %s missing message", k.Path)
		}
	}
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Errorf("Reordered = %v", result.Reordered)
	}
	if result.PackBack.Options.Dir != "out" || result.PackBack.Options.Mode != ModePreserve {
		t.Errorf("PackBack.Options = %#v", result.PackBack.Options)
	}
	if strings.Join(result.PackBack.Flags, " ") != "-m preserve" {
		t.Errorf("PackBack.Flags = %v", result.PackBack.Flags)
	}
	wantFiles := []string{"@.yml", "jobs/build.yml", "jobs/lint.yml", "jobs/test.yml"}
	if strings.Join(result.Files, ",") != strings.Join(wantFiles, ",") {
		t.Errorf("Files = %v, want %v", result.Files, wantFiles)
	}
	if result.Summary() == "" || result.Tree() == "" {
		t.Fatal("Tree and Summary must be rendered from the structured result")
	}
	if !strings.Contains(result.Tree(), "jobs/") {
		t.Errorf("tree:\n%s", result.Tree())
	}

	helm, err := Unpack(context.Background(), UnpackOptions{
		File:   "testdata/unpack/helm.yml",
		Dir:    "out",
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("helm Unpack: %v", err)
	}
	wantHelm := map[string]UnpackReason{
		"replicaCount":    UnpackReasonNotAMap,
		"image":           UnpackReasonNotAMap,
		"ingress.enabled": UnpackReasonNotAMap,
		"ingress.hosts":   UnpackReasonNotAMap,
		"service":         UnpackReasonNotAMap,
	}
	gotHelm := map[string]UnpackKept{}
	for _, k := range helm.Kept {
		gotHelm[k.Path] = k
	}
	for path, reason := range wantHelm {
		k, ok := gotHelm[path]
		if !ok {
			t.Errorf("helm missing kept %s", path)
			continue
		}
		if k.Reason != reason {
			t.Errorf("helm kept %s reason = %q, want %q", path, k.Reason, reason)
		}
		if k.Message == "" || k.Message == string(k.Reason) {
			t.Errorf("helm kept %s message = %q, want human text", path, k.Message)
		}
	}
}

func TestUnpack_ComposeEnvironmentTree(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, "testdata/unpack/compose.yml", dest, UnpackOptions{Split: []string{"services.*.environment"}})
	wantSplits := map[string]string{
		"services":                 "services/db/,services/web/",
		"services.web":             "services/web/environment/",
		"services.web.environment": "services/web/environment/APP_ENV.yml,services/web/environment/LOG_LEVEL.yml",
		"services.db":              "services/db/environment/",
		"services.db.environment":  "services/db/environment/POSTGRES.yml",
	}
	if len(result.Splits) != len(wantSplits) {
		t.Fatalf("Splits = %#v", result.Splits)
	}
	for _, s := range result.Splits {
		if strings.Join(s.Files, ",") != wantSplits[s.Path] {
			t.Errorf("split %s files = %v, want %s", s.Path, s.Files, wantSplits[s.Path])
		}
	}
	for _, name := range []string{
		"services/web/environment/APP_ENV.yml",
		"services/web/environment/LOG_LEVEL.yml",
		"services/db/environment/POSTGRES.yml",
		"services/web/@.yml",
		"services/db/@.yml",
	} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestUnpack_UppercaseExtensions(t *testing.T) {
	body := "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n"
	for _, name := range []string{"in.YML", "in.Yaml", "in.YAML"} {
		t.Run(name, func(t *testing.T) {
			file := writeUnpackInput(t, name, body)
			dest := filepath.Join(t.TempDir(), "out")
			result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
			wantExt := ".yml"
			if strings.HasSuffix(strings.ToLower(name), ".yaml") {
				wantExt = ".yaml"
			}
			for _, rel := range result.Files {
				if !strings.HasSuffix(rel, wantExt) {
					t.Errorf("file %s does not use %s", rel, wantExt)
				}
			}
			if _, err := os.Stat(filepath.Join(dest, "jobs", "build"+wantExt)); err != nil {
				t.Fatalf("missing packed file: %v", err)
			}
			got := packPreserve(t, dest)
			if len(strings.TrimSpace(string(got))) == 0 {
				t.Fatal("pack of unpacked tree loaded no files")
			}
			if !strings.Contains(string(got), "build:") {
				t.Fatalf("packed output:\n%s", got)
			}
		})
	}
}

func TestUnpack_NestedReorderAndStays(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    env:\n      A:\n        x: 1\n  test:\n    z: 3\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs.build"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("Reordered = %v, want [jobs]", result.Reordered)
	}
	if result.RootReordered {
		t.Fatal("root should not be reported reordered")
	}
	found := false
	for _, k := range result.Kept {
		if k.Path == "jobs.test" && k.Reason == UnpackReasonNotSelected {
			found = true
		}
	}
	if !found {
		t.Fatalf("nested stay missing: %#v", result.Kept)
	}

	file = writeUnpackInput(t, "b.yml", "alpha: keep\nzeta:\n  x: 1\n")
	result, err = Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.RootReordered || len(result.Reordered) != 0 {
		t.Fatalf("kept alpha plus extracted zeta should not reorder: root=%v nested=%v", result.RootReordered, result.Reordered)
	}
}

func TestUnpack_YAMLVersionMatchesPack(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "%YAML 1.2\n---\njobs:\n  build:\n    ok: yes\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "yes") {
		t.Fatalf("YAML 1.2 should keep yes as a string:\n%s", got)
	}
	if result.PackBack.Options.YAMLVersion != YAMLVersionAuto {
		t.Errorf("PackBack version = %q", result.PackBack.Options.YAMLVersion)
	}

	file = writeUnpackInput(t, "b.yml", "%YAML 1.1\n---\njobs:\n  build:\n    a: yes\n    b: y\n")
	dest = filepath.Join(t.TempDir(), "out11")
	result = unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}, YAMLVersion: YAMLVersion11})
	got, err := Pack(context.Background(), result.PackBack.Options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "true") {
		t.Fatalf("YAML 1.1 should read yes and y as booleans:\n%s", got)
	}
	if strings.Join(result.PackBack.Flags, " ") != "-m preserve --yaml-version 1.1" {
		t.Errorf("flags = %v", result.PackBack.Flags)
	}
}

func TestUnpack_ForceLeftoversAndRollback(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "notes.yml"), []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("leftover yaml should fail self-check, got %v", err)
	}
	if !strings.Contains(err.Error(), "notes.yml") {
		t.Errorf("error should name the leftover: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "jobs")); statErr == nil {
		t.Fatal("failed force unpack wrote planned files")
	}

	if err := os.Remove(filepath.Join(dest, "notes.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "readme.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}, Force: true})
	if !strings.Contains(result.Summary(), "left in place readme.txt") {
		t.Errorf("leftover should be reported:\n%s", result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "readme.txt")); err != nil {
		t.Fatal("pre-existing file was removed")
	}

	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.MkdirAll(filepath.Join(blocked, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: blocked, Split: []string{"jobs"}, Force: true})
	if err == nil {
		t.Fatal("planned path that is a directory should fail")
	}
	wantDir := "cannot write jobs/build.yml: a directory with that name already exists in " + blocked
	if err.Error() != wantDir {
		t.Errorf("error = %q, want %q", err, wantDir)
	}
	if strings.Contains(err.Error(), "fyaml-unpack-") {
		t.Errorf("error leaked a temp path: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(blocked, "@.yml")); statErr == nil {
		t.Fatal("failed write left a file created in this run")
	}
	if _, statErr := os.Stat(filepath.Join(blocked, "jobs", "build.yml")); statErr != nil {
		t.Fatal("pre-existing directory was removed")
	}

	direct := filepath.Join(t.TempDir(), "direct")
	if err := os.MkdirAll(filepath.Join(direct, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err = writeUnpackTree(direct, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"jobs/build.yml": []byte("x: 1\n"),
		"jobs/test.yml":  []byte("y: 2\n"),
	}, true)
	if err == nil {
		t.Fatal("write onto a directory should fail")
	}
	if _, statErr := os.Stat(filepath.Join(direct, "@.yml")); statErr == nil {
		t.Fatal("rollback left @.yml")
	}
	if _, statErr := os.Stat(filepath.Join(direct, "jobs", "test.yml")); statErr == nil {
		t.Fatal("rollback left a file created in this run")
	}
	if _, statErr := os.Stat(filepath.Join(direct, "jobs", "build.yml")); statErr != nil {
		t.Fatal("pre-existing directory was removed")
	}
}

func TestUnpack_StrictOrderOutsideSplitMaps(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    z: 1\n    a: 2\n")
	dest := filepath.Join(t.TempDir(), "out")
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	body, err := os.ReadFile(filepath.Join(dest, "jobs", "build.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(string(body), "z:") > strings.Index(string(body), "a:") {
		t.Fatalf("file order changed:\n%s", body)
	}
	got := packPreserve(t, dest)
	if strings.Index(string(got), "z:") > strings.Index(string(got), "a:") {
		t.Fatalf("packed order inside the file changed:\n%s", got)
	}
}

func TestUnpack_NameSafety(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  café:\n    x: 1\n  cafe\u0301:\n    y: 2\n  CON:\n    z: 3\n  \"trail.\":\n    w: 4\n  ok:\n    q: 5\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	summary := result.Summary()
	for _, want := range []string{"café", "CON", "trail."} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing kept %s:\n%s", want, summary)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "ok.yml")); err != nil {
		t.Fatalf("safe key should split: %v\n%s", err, summary)
	}
}

func TestUnpack_EmptyRootAndAPI(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "{}\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{})
	if !strings.Contains(result.Summary(), "empty map: wrote @.yml") {
		t.Fatalf("summary:\n%s", result.Summary())
	}
	body, err := os.ReadFile(filepath.Join(dest, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "{}") {
		t.Fatalf("@.yml = %s", body)
	}
	if result.RootReordered {
		t.Fatal("empty root should not be reordered")
	}
}

func TestUnpack_MinorFindings(t *testing.T) {
	file := writeUnpackInput(t, "alias.yml", "base: &k name\njobs:\n  *k:\n    x: 1\n  build:\n    y: 2\n")
	result, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: "out", Split: []string{"jobs"}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Summary(), "*k") && !strings.Contains(result.Summary(), "alias") {
		// alias keys stay; the display must not be a node kind number
		if strings.Contains(result.Summary(), "kept 4:") || strings.Contains(result.Summary(), "kept 8:") {
			t.Fatalf("alias key displayed as a node kind:\n%s", result.Summary())
		}
	}

	file = writeUnpackInput(t, "deep.yml", "jobs:\n  build:\n    env:\n      A:\n        x: 1\n    steps:\n      y: 2\n  test:\n    z: 3\n")
	dest := filepath.Join(t.TempDir(), "out")
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs", "jobs.build"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build", "env.yml")); err != nil {
		t.Fatalf("deeper split should write jobs/build/env.yml: %v", err)
	}

	file = writeUnpackInput(t, "tag.yml", "!Root\njobs:\n  build:\n    x: 1\n")
	dest = filepath.Join(t.TempDir(), "tagged")
	result = unpackTo(t, file, dest, UnpackOptions{})
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "!Root") && !strings.Contains(result.Summary(), "kept") {
		t.Fatalf("root tag was lost:\npacked:\n%s\nsummary:\n%s", got, result.Summary())
	}

	long := strings.Repeat("a", 256)
	file = writeUnpackInput(t, "long.yml", "jobs:\n  "+long+":\n    x: 1\n  ok:\n    y: 2\n")
	dest = filepath.Join(t.TempDir(), "long")
	result = unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "unsafe") && !strings.Contains(result.Summary(), "kept jobs.") {
		t.Fatalf("long name should stay:\n%s", result.Summary())
	}
}

func TestUnpack_KeptChildrenWhenParentCannotSplit(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  \"quoted\":\n    a: 1\n  \"q2\":\n    b: 1\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary()
	if !strings.Contains(summary, "kept jobs.quoted: its quoting can't be kept in a file name") {
		t.Errorf("summary:\n%s", summary)
	}
	if !strings.Contains(summary, "kept jobs.q2: its quoting can't be kept in a file name") {
		t.Errorf("summary:\n%s", summary)
	}
	if strings.Contains(summary, "no map children to split") {
		t.Errorf("parent should not hide the child reasons:\n%s", summary)
	}
	if len(result.Kept) != 2 {
		t.Fatalf("Kept = %#v", result.Kept)
	}
}

func TestUnpack_NormalisationCollisionMessage(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  café:\n    x: 1\n  cafe\u0301:\n    y: 2\n  ok:\n    z: 3\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary()
	if !strings.Contains(summary, "same name as a sibling after Unicode normalisation") {
		t.Errorf("summary:\n%s", summary)
	}
	if strings.Contains(summary, "case-insensitive collision") {
		t.Errorf("NFC collision used the case wording:\n%s", summary)
	}
}

type captureLogger struct{ b strings.Builder }

func (c *captureLogger) Debugf(format string, args ...interface{}) {
	fmt.Fprintf(&c.b, format+"\n", args...)
}
func (c *captureLogger) Warnf(format string, args ...interface{}) {
	fmt.Fprintf(&c.b, format+"\n", args...)
}

func TestUnpack_SelfCheckWarningsStayOnInput(t *testing.T) {
	empty := writeUnpackInput(t, "empty.yml", "{}\n")
	var emptyLog captureLogger
	if _, err := Unpack(context.Background(), UnpackOptions{
		File: empty, Dir: filepath.Join(t.TempDir(), "out"), DryRun: true, Logger: &emptyLog,
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(emptyLog.b.String(), "fyaml-unpack-") || strings.Contains(emptyLog.b.String(), "no YAML/JSON files found") {
		t.Errorf("self-check warning leaked:\n%s", emptyLog.b.String())
	}

	file := writeUnpackInput(t, "v11.yml", "yes: 1\njobs:\n  build:\n    x: 1\n")
	var log captureLogger
	if _, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
		YAMLVersion: YAMLVersion11, Logger: &log,
	}); err != nil {
		t.Fatal(err)
	}
	got := log.b.String()
	if strings.Count(got, "YAML 1.1") != 1 {
		t.Errorf("YAML 1.1 warning should appear once, got:\n%s", got)
	}
	if !strings.Contains(got, "v11.yml") {
		t.Errorf("warning should name the input:\n%s", got)
	}
	if strings.Contains(got, "@.yml") || strings.Contains(got, "fyaml-unpack-") {
		t.Errorf("warning leaked a self-check path:\n%s", got)
	}
}

func allowedReorderPaths(result *UnpackResult) map[string]bool {
	out := map[string]bool{}
	if result == nil {
		return out
	}
	if result.RootReordered {
		out[""] = true
	}
	for _, path := range result.Reordered {
		out[path] = true
	}
	return out
}

func TestPlannedPath_OrderPrefix(t *testing.T) {
	got := plannedPath(plannedFile{Rel: "alerts/@api.yml", OrderPrefix: 10})
	if got != "alerts/@010-api.yml" {
		t.Errorf("plannedPath = %q", got)
	}
}
