package unpack_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/jksmth/fyaml/v2"
	"github.com/jksmth/fyaml/v2/internal/unpack"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/testutil"
)

func packDir(ctx context.Context, dir, mode, yamlVersion string, includesOff bool) ([]byte, error) {
	includes := fyaml.IncludesOn
	if includesOff {
		includes = fyaml.IncludesOff
	}
	return fyaml.Pack(ctx, fyaml.PackOptions{Dir: dir, Mode: fyaml.Mode(mode), Includes: includes, YAMLVersion: fyaml.YAMLVersion(yamlVersion), Logger: fyaml.NopLogger()})
}

func packPreserve(t *testing.T, dir string) []byte {
	t.Helper()
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve, Includes: fyaml.IncludesOff})
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	return got
}

func assertPackBack(t *testing.T, file, dest string) {
	t.Helper()
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	packed := packPreserve(t, dest)
	want, got := testutil.DecodeValue(t, source), testutil.DecodeValue(t, packed)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("packed values differ\npacked:\n%s\nsource:\n%s", packed, source)
	}
	canonical, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dest, Mode: fyaml.ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	if got := testutil.DecodeValue(t, canonical); !reflect.DeepEqual(got, want) {
		t.Fatalf("canonical values differ\npacked:\n%s\nsource:\n%s", canonical, source)
	}
	if got, want := testutil.CommentTexts(packed), testutil.CommentTexts(source); !reflect.DeepEqual(got, want) {
		t.Fatalf("comments differ\npacked: %q\nsource: %q", got, want)
	}
}

func packForUnpack(ctx context.Context, req unpack.PackRequest) ([]byte, error) {
	return packDir(ctx, req.Dir, req.Mode, req.YAMLVersion, req.IncludesOff)
}

func withPack(opts unpack.Options) unpack.Options {
	if opts.Pack == nil {
		opts.Pack = packForUnpack
	}
	return opts
}

func unpackTo(t *testing.T, file, dest string, opts unpack.Options) *unpack.Result {
	t.Helper()
	opts.File = file
	opts.Dir = dest
	result, err := unpack.Unpack(context.Background(), withPack(opts))
	if err != nil {
		t.Fatalf("unpack.Unpack: %v", err)
	}
	return result
}

func TestUnpack_StayReasons(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		split   []string
		want    []string
		reason  unpack.Reason
		path    string
		present string
		parent  string
	}{
		{
			name: "not selected", body: "name: ci\njobs:\n  build:\n    x: 1\n",
			split:  []string{"jobs"},
			reason: unpack.ReasonNotSelected, path: "name", parent: "@.yml", present: "name: ci",
		},
		{
			name: "not a map", body: "jobs:\n  build:\n    x: 1\n  name: ci\n",
			split:  []string{"jobs"},
			reason: unpack.ReasonScalar, path: "jobs.name", parent: filepath.Join("jobs", "@.yml"), present: "name: ci",
		},
		{
			name: "empty map", body: "a:\n  e: {}\n  g:\n    y: 2\n",
			split: []string{"a"}, want: []string{"kept a.e: empty map"},
			reason: unpack.ReasonEmptyMap, path: "a.e", parent: filepath.Join("a", "@.yml"), present: "e: {}",
		},
		{
			name: "unsafe name", body: "jobs:\n  \"a/b\":\n    x: 1\n  ok:\n    y: 2\n",
			split: []string{"jobs"}, want: []string{"unsafe file name"},
			reason: unpack.ReasonUnsafeName, path: "jobs.a/b", parent: filepath.Join("jobs", "@.yml"), present: `"a/b"`,
		},
		{
			name: "comment", body: "jobs:\n  # lint job\n  lint:\n    y: 2\n  build:\n    x: 1\n",
			split: []string{"jobs"}, want: []string{"kept jobs.lint: has a comment that a file or folder can't hold"},
			reason: unpack.ReasonComment, path: "jobs.lint", parent: filepath.Join("jobs", "@.yml"), present: "# lint job",
		},
		{
			name: "alias order", body: "jobs:\n  zzz:\n    def: &perm\n      x: 1\n  aaa:\n    use: *perm\n",
			split: []string{"jobs"}, want: []string{"kept jobs.zzz:", "jobs.aaa"},
			reason: unpack.ReasonAliasOrder, path: "jobs.zzz", parent: filepath.Join("jobs", "@.yml"), present: "&perm",
		},
		{
			name: "key style", body: "jobs:\n  \"quoted\":\n    x: 1\n  ok:\n    y: 2\n",
			split: []string{"jobs"}, want: []string{"kept jobs.quoted: its quoting can't be kept in a file name"},
			reason: unpack.ReasonKeyStyle, path: "jobs.quoted", parent: filepath.Join("jobs", "@.yml"), present: `"quoted"`,
		},
		{
			name: "value style", body: "a:\n  f: {x: 1}\n  g:\n    y: 2\n",
			split: []string{"a"}, want: []string{"kept a.f: flow style can't be kept in a file"},
			reason: unpack.ReasonValueStyle, path: "a.f", parent: filepath.Join("a", "@.yml"), present: "f: {x: 1}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "in.yml", tt.body)
			dest := testutil.Dest(t)
			result := unpackTo(t, file, dest, unpack.Options{Split: tt.split})
			for _, want := range tt.want {
				if !strings.Contains(result.Summary(), want) {
					t.Errorf("summary missing %q:\n%s", want, result.Summary())
				}
			}
			found := false
			for _, k := range result.Kept {
				if k.Path == tt.path && k.Reason == tt.reason {
					found = true
					if k.Message == "" {
						t.Errorf("kept %s missing message", k.Path)
					}
				}
			}
			if !found {
				t.Fatalf("unpack.Kept = %#v, want %s %s", result.Kept, tt.path, tt.reason)
			}
			body, err := os.ReadFile(filepath.Join(dest, tt.parent))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), tt.present) {
				t.Errorf("%s missing %q:\n%s", tt.parent, tt.present, body)
			}
			assertPackBack(t, file, dest)
		})
	}
}

func TestUnpack_ReasonPerCause(t *testing.T) {
	tests := []struct {
		name, body, path string
		want             unpack.Reason
	}{
		{"alias", "jobs:\n  one: &x\n    a: 1\n  two: *x\n  three:\n    a: 1\n", "jobs.two", unpack.ReasonAlias},
		{"non-string key", "jobs:\n  1:\n    a: 1\n  two:\n    a: 1\n", "jobs.1", unpack.ReasonNonStringKey},
		{"case collision", "jobs:\n  A:\n    a: 1\n  a:\n    a: 1\n  two:\n    a: 1\n", "jobs.A", unpack.ReasonNameCollision},
		{"file and folder share a name", "jobs:\n  foo:\n    a: 1\n  foo.yml:\n    a: 1\n  two:\n    a: 1\n", `jobs["foo.yml"]`, unpack.ReasonNameCollision},
		{"anchor on value", "jobs:\n  one: &x\n    a: 1\n  two:\n    a: 1\n", "jobs.one", unpack.ReasonAnchor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "a.yml", tt.body)
			result := unpackTo(t, file, testutil.Dest(t), unpack.Options{Split: []string{"jobs"}})
			for _, k := range result.Kept {
				if k.Path == tt.path {
					if k.Reason != tt.want {
						t.Fatalf("reason = %q, want %q", k.Reason, tt.want)
					}
					return
				}
			}
			t.Fatalf("%s was not kept: %#v", tt.path, result.Kept)
		})
	}
}

func TestUnpack_EmptyFolderMapIsEmptyMap(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "a: {}\nb:\n  z: 1\n")
	result := unpackTo(t, file, testutil.Dest(t), unpack.Options{Split: []string{"a", "b"}})
	for _, k := range result.Kept {
		if k.Path == "a" {
			if k.Reason != unpack.ReasonEmptyMap {
				t.Fatalf("reason = %q, want %q", k.Reason, unpack.ReasonEmptyMap)
			}
			return
		}
	}
	t.Fatalf("a was not kept: %#v", result.Kept)
}

func TestUnpack_RefusesDuplicateKeys(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"top level", "b: 1\na: 2\nb: 3\n", `line 3:1: mapping key "b" already defined at line 1`},
		{"split map", "jobs:\n  build:\n    x: 1\n  build:\n    x: 2\n", `line 4:3: mapping key "build" already defined at line 2`},
		{"inside a list", "a:\n  - k: 1\n    k: 1\n", `line 3:5: mapping key "k" already defined at line 2`},
		{"same integer", "a:\n  1: x\n  0x1: y\n", `line 3:3: mapping key "0x1" already defined at line 2`},
		{"same text", "a:\n  1: x\n  \"1\": y\n", `line 3:3: mapping key "1" already defined at line 2`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "a.yml", tt.body)
			_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: testutil.Dest(t)}))
			if !errors.Is(err, unpack.ErrUnpackInvalidYAML) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want unpack.ErrUnpackInvalidYAML containing %q", err, tt.want)
			}
		})
	}
}

func TestUnpack_KeyAndValueStyles(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		split  []string
		want   []string
		parent string
	}{
		{
			name:  "quoted on and tagged keys",
			body:  "jobs:\n  \"quoted\":\n    x: 1\n  on:\n    y: 2\n  !!str tagged:\n    z: 3\n  ok:\n    w: 4\n",
			split: []string{"jobs"},
			want: []string{
				"kept jobs.quoted: its quoting can't be kept in a file name",
				"kept jobs.on: a file name would quote this key",
				"kept jobs.tagged: its tag can't be kept in a file name",
			},
			parent: filepath.Join("jobs", "@.yml"),
		},
		{
			name:   "explicit !!map file",
			body:   "a:\n  t: !!map\n    x: 1\n  g:\n    y: 2\n",
			split:  []string{"a"},
			want:   []string{"kept a.t: a !!map tag can't be kept in a file"},
			parent: filepath.Join("a", "@.yml"),
		},
		{
			name:   "flow parent folder",
			body:   "a: {e: {x: 1}, g: {y: 2}}\nb:\n  z: 3\n",
			split:  []string{"a", "b"},
			want:   []string{"kept a: flow style can't be kept in a folder"},
			parent: "@.yml",
		},
		{
			name:   "tagged parent folder",
			body:   "a: !MyMap\n  e:\n    x: 1\n  g:\n    y: 2\nb:\n  z: 3\n",
			split:  []string{"a", "b"},
			want:   []string{"kept a: its tag can't be kept in a folder"},
			parent: "@.yml",
		},
		{
			name:   "flow folder child",
			body:   "a:\n  e: {inner: {x: 1}}\n  g:\n    y: 2\n",
			split:  []string{"a.*"},
			want:   []string{"kept a.e: flow style can't be kept in a folder"},
			parent: filepath.Join("a", "@.yml"),
		},
		{
			name:   "non-string key",
			body:   "jobs:\n  true:\n    x: 1\n  ok:\n    y: 2\n",
			split:  []string{"jobs"},
			want:   []string{"non-string key"},
			parent: filepath.Join("jobs", "@.yml"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "in.yml", tt.body)
			dest := testutil.Dest(t)
			result := unpackTo(t, file, dest, unpack.Options{Split: tt.split})
			for _, want := range tt.want {
				if !strings.Contains(result.Summary(), want) {
					t.Errorf("summary missing %q:\n%s", want, result.Summary())
				}
			}
			if _, err := os.Stat(filepath.Join(dest, tt.parent)); err != nil {
				t.Fatal(err)
			}
			assertPackBack(t, file, dest)
		})
	}
}

func TestUnpack_CustomTagMapFileStillSplits(t *testing.T) {
	file := testutil.WriteInput(t, "in.yml", "a:\n  t: !MyMap\n    x: 1\n  g:\n    y: 2\n")
	dest := testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{Split: []string{"a"}})
	if _, err := os.Stat(filepath.Join(dest, "a", "t.yml")); err != nil {
		t.Fatalf("custom-tagged map should become a file: %v\n%s", err, result.Summary())
	}
	assertPackBack(t, file, dest)
}

func TestUnpack_DottedAndUnsafeKeys(t *testing.T) {
	file := testutil.WriteInput(t, "cfg.yml", `config:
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
	dest := testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{Split: []string{`config["app.yaml"]`, "jobs"}})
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

func TestUnpack_NameSafety(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  café:\n    x: 1\n  cafe\u0301:\n    y: 2\n  CON:\n    z: 3\n  \"trail.\":\n    w: 4\n  Foo:\n    a: 1\n  foo:\n    b: 2\n  ok:\n    q: 5\n")
	dest := testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	want := map[string]unpack.Reason{
		"jobs.café":       unpack.ReasonNameCollision,
		"jobs.cafe\u0301": unpack.ReasonNameCollision,
		"jobs.CON":        unpack.ReasonUnsafeName,
		`jobs["trail."]`:  unpack.ReasonUnsafeName,
		"jobs.Foo":        unpack.ReasonNameCollision,
		"jobs.foo":        unpack.ReasonNameCollision,
	}
	got := map[string]unpack.Reason{}
	for _, k := range result.Kept {
		got[k.Path] = k.Reason
	}
	for path, reason := range want {
		if got[path] != reason {
			t.Errorf("kept %s reason = %q, want %q\nKept = %#v", path, got[path], reason, result.Kept)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "ok.yml")); err != nil {
		t.Fatalf("safe key should split: %v\n%s", err, result.Summary())
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "Foo.yml")); err == nil {
		t.Fatal("Foo.yml should not be written")
	}
}

func TestUnpack_FileNameLengthIncludesExtension(t *testing.T) {
	for _, n := range []int{252, 253, 254, 255} {
		key := strings.Repeat("a", n)
		file := testutil.WriteInput(t, "long.yml", "jobs:\n  "+key+":\n    x: 1\n  ok:\n    y: 2\n")
		result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
			File: file, Dir: testutil.Dest(t), Split: []string{"jobs"}, DryRun: true,
		}))
		if err != nil {
			t.Fatalf("%d-byte key: %v", n, err)
		}
		if !strings.Contains(result.Summary(), "kept jobs."+key) {
			t.Errorf("%d-byte .yml key should stay:\n%s", n, result.Summary())
		}
	}
	key := strings.Repeat("b", 251)
	file := testutil.WriteInput(t, "ok.yml", "jobs:\n  "+key+":\n    x: 1\n")
	dest := testutil.Dest(t)
	unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", key+".yml")); err != nil {
		t.Fatalf("251-byte .yml key should split: %v", err)
	}

	file = testutil.WriteInput(t, "long.yaml", "jobs:\n  "+key+":\n    x: 1\n  ok:\n    y: 2\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), Split: []string{"jobs"}, DryRun: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Summary(), "kept jobs."+key) {
		t.Errorf("251-byte .yaml key should stay:\n%s", result.Summary())
	}
}

func TestUnpack_PackedOrderUsesPackSort(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		reordered []string
	}{
		{name: "digit before at", body: "jobs:\n  name: ci\n  1build:\n    x: 1\n  lint:\n    y: 2\n", reordered: []string{"jobs"}},
		{name: "dash before at", body: "jobs:\n  name: ci\n  -build:\n    x: 1\n  lint:\n    y: 2\n", reordered: []string{"jobs"}},
		{name: "underscore after at", body: "jobs:\n  _keep: 1\n  lint:\n    y: 2\n"},
		{name: "already ordered", body: "jobs:\n  build:\n    x: 1\n  lint:\n    y: 2\n"},
		{name: "top level", body: "name: ci\njobs:\n  lint:\n    y: 2\nenv: {}\n", reordered: []string{""}},
		{name: "kept scalar then extracted map", body: "alpha: keep\nzeta:\n  x: 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "in.yml", tt.body)
			result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
				File: file, Dir: testutil.Dest(t), Split: []string{"jobs"}, DryRun: true,
			}))
			if tt.name == "kept scalar then extracted map" {
				result, err = unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: testutil.Dest(t), DryRun: true}))
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(result.Reordered, ",") != strings.Join(tt.reordered, ",") || len(result.Reordered) != len(tt.reordered) {
				t.Fatalf("Reordered = %q, want %q", result.Reordered, tt.reordered)
			}
		})
	}
}

func TestUnpack_NestedReorderAndStays(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    env:\n      A:\n        x: 1\n  test:\n    z: 3\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), Split: []string{"jobs.build"}, DryRun: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("Reordered = %v, want [jobs]", result.Reordered)
	}
	found := false
	for _, k := range result.Kept {
		if k.Path == "jobs.test" && k.Reason == unpack.ReasonNotSelected {
			found = true
		}
	}
	if !found {
		t.Fatalf("nested stay missing: %#v", result.Kept)
	}
}

func TestUnpack_RoundTripUsesReportedReorders(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  lint:\n    y: 2\n  build:\n    x: 1\n")
	dest := testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("Reordered = %v, want [jobs]", result.Reordered)
	}
	want := "jobs:\n  build:\n    x: 1\n  lint:\n    y: 2\n"
	if got := string(packPreserve(t, dest)); got != want {
		t.Fatalf("packed = %q, want %q", got, want)
	}
}

func TestUnpack_TrailingComments(t *testing.T) {
	tests := []struct {
		name, body string
		split      []string
		kept       string
	}{
		{
			name: "commented-out entries before a blank line",
			body: "services:\n  web:\n    image: nginx\n  db:\n    image: pg\n  # old:\n  #   image: x\n\nvolumes:\n  data:\n    driver: local\n  # cache:\n  #   driver: local\n\nnetworks:\n  net:\n    driver: bridge\n",
			kept: "services.db",
		},
		{
			name: "comment at the end of a job",
			body: "jobs:\n  test:\n    x: 1\n    # todo\n\n  build:\n    x: 1\n",
		},
		{
			// Both jobs/build.yml and jobs/@.yml would lose the second comment.
			name:  "two trailing comments in a value",
			body:  "jobs:\n  test:\n    x: 1\n  build:\n    steps:\n      - run\n      # first\n    # second\nlast: 1\n",
			split: []string{"jobs"},
			kept:  "jobs",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := testutil.WriteInput(t, "a.yml", tt.body)
			dest := testutil.Dest(t)
			result := unpackTo(t, file, dest, unpack.Options{Split: tt.split})
			assertPackBack(t, file, dest)
			kept := ""
			for _, k := range result.Kept {
				if k.Reason == unpack.ReasonComment && kept == "" {
					kept = k.Path
				}
			}
			if kept != tt.kept {
				t.Fatalf("first key kept for a comment = %q, want %q\n%s", kept, tt.kept, result.Summary())
			}
		})
	}
}

func TestUnpack_RefusesReboundAlias(t *testing.T) {
	// Pack reads jobs/alpha.yml before jobs/build.yml, so the alias in build would
	// read the second &env. Preserve output alone looks the same.
	file := testutil.WriteInput(t, "a.yml", "defaults: &env\n  T: 1\njobs:\n  build:\n    env: *env\n  alpha:\n    env: &env\n      T: 2\n")
	dest := testutil.Dest(t)
	_, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: dest}))
	if !errors.Is(err, unpack.ErrUnpackSelfCheck) || !strings.Contains(err.Error(), "T: 1") {
		t.Fatalf("err = %v, want unpack.ErrUnpackSelfCheck showing T: 1", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("destination was written: %v", err)
	}
}

func TestUnpack_Aliases(t *testing.T) {
	file := testutil.WriteInput(t, "ci.yml", `permissions: &default_permissions
  contents: read
jobs:
  lint:
    permissions: *default_permissions
  build:
    permissions: *default_permissions
`)
	dest := testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	if strings.Contains(result.Summary(), "enable-anchors") {
		t.Errorf("did not expect --enable-anchors:\n%s", result.Summary())
	}
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "*default_permissions") {
		t.Errorf("packed output lost alias:\n%s", got)
	}
	assertPackBack(t, file, dest)

	file = testutil.WriteInput(t, "cross.yml", "jobs:\n  zzz:\n    def: &perm\n      x: 1\n  aaa:\n    use: *perm\n")
	dest = testutil.Dest(t)
	result = unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "aaa.yml")); err != nil {
		t.Fatalf("alias user should still split: %v\n%s", err, result.Summary())
	}
	assertPackBack(t, file, dest)

	var b strings.Builder
	b.WriteString("jobs:\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "  z%02d:\n", i)
		if i == 0 {
			fmt.Fprintf(&b, "    def: &a%02d\n      x: 1\n", i)
			continue
		}
		fmt.Fprintf(&b, "    def: &a%02d\n      prev: *a%02d\n", i, i-1)
	}
	b.WriteString("  aaa:\n    use: *a99\n")
	file = testutil.WriteInput(t, "chain.yml", b.String())
	dest = testutil.Dest(t)
	result = unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "aaa.yml")); err != nil {
		t.Fatalf("alias user should still split: %v\n%s", err, result.Summary())
	}
	assertPackBack(t, file, dest)

	file = testutil.WriteInput(t, "ordered-chain.yml", "jobs:\n  a:\n    def: &p\n      x: 1\n  b:\n    def: &q\n      u: *p\n  c:\n    use: *q\n")
	dest = testutil.Dest(t)
	result = unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs"}})
	for _, name := range []string{"a.yml", "b.yml", "c.yml"} {
		if _, err := os.Stat(filepath.Join(dest, "jobs", name)); err != nil {
			t.Fatalf("chained alias should split into jobs/%s: %v\n%s", name, err, result.Summary())
		}
	}
	assertPackBack(t, file, dest)

	file = testutil.WriteInput(t, "root.yml", "jobs:\n  zzz:\n    def: &perm\n      x: 1\nuse: *perm\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), Split: []string{"jobs"}, DryRun: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary()
	if strings.Contains(summary, "used by ,") || strings.Contains(summary, "used by  ,") {
		t.Fatalf("alias message lost the user path:\n%s", summary)
	}
	if !strings.Contains(summary, "use") && !strings.Contains(summary, "@.yml") {
		t.Fatalf("alias message should name the key or the root @ file:\n%s", summary)
	}

	file = testutil.WriteInput(t, "alias.yml", "base: &k name\njobs:\n  *k:\n    x: 1\n  build:\n    y: 2\n")
	result, err = unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: "out", Split: []string{"jobs"}, DryRun: true}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Summary(), "kept 4:") || strings.Contains(result.Summary(), "kept 8:") {
		t.Fatalf("alias key displayed as a node kind:\n%s", result.Summary())
	}
}

func TestUnpack_KeptChildrenWhenParentCannotSplit(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  \"quoted\":\n    a: 1\n  \"q2\":\n    b: 1\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), Split: []string{"jobs"}, DryRun: true,
	}))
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
	want := map[string]unpack.Reason{
		"jobs":        unpack.ReasonNotExtracted,
		"jobs.quoted": unpack.ReasonKeyStyle,
		"jobs.q2":     unpack.ReasonKeyStyle,
	}
	if len(result.Kept) != len(want) {
		t.Fatalf("unpack.Kept = %#v", result.Kept)
	}
	for _, k := range result.Kept {
		if want[k.Path] != k.Reason {
			t.Errorf("kept %s reason = %q, want %q", k.Path, k.Reason, want[k.Path])
		}
	}
}

func TestUnpack_KeptIncludesMapsThatStayWhole(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "jobs:\n  build:\n    env:\n      X: 1\n      Y:\n        z: 2\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), Split: []string{"jobs.build.env.X"}, DryRun: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]unpack.Reason{
		"jobs":             unpack.ReasonNotExtracted,
		"jobs.build":       unpack.ReasonNotExtracted,
		"jobs.build.env":   unpack.ReasonNotExtracted,
		"jobs.build.env.X": unpack.ReasonScalar,
		"jobs.build.env.Y": unpack.ReasonNotSelected,
	}
	if len(result.Kept) != len(want) {
		t.Fatalf("unpack.Kept = %#v", result.Kept)
	}
	for _, k := range result.Kept {
		if want[k.Path] != k.Reason {
			t.Errorf("kept %s reason = %q, want %q", k.Path, k.Reason, want[k.Path])
		}
	}
}

func TestUnpack_RootTagFallbackRebuildsResult(t *testing.T) {
	file := testutil.WriteInput(t, "tag.yml", "!Root\njobs:\n  build:\n    x: 1\n")
	result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{
		File: file, Dir: testutil.Dest(t), DryRun: true,
	}))
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary()
	if strings.Contains(summary, "split jobs into") {
		t.Fatalf("fallback left a false split:\n%s", summary)
	}
	if len(result.Reordered) != 0 {
		t.Fatalf("fallback left a false reorder:\n%s", summary)
	}
	if len(result.Splits) != 0 {
		t.Fatalf("Splits = %#v", result.Splits)
	}

	dest := testutil.Dest(t)
	written := unpackTo(t, file, dest, unpack.Options{})
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "!Root") && !strings.Contains(written.Summary(), "kept") {
		t.Fatalf("root tag was lost:\npacked:\n%s\nsummary:\n%s", got, written.Summary())
	}
}

func TestUnpack_DeeperSplitAndEmptyRoot(t *testing.T) {
	file := testutil.WriteInput(t, "deep.yml", "jobs:\n  build:\n    env:\n      A:\n        x: 1\n    steps:\n      y: 2\n  test:\n    z: 3\n")
	dest := testutil.Dest(t)
	unpackTo(t, file, dest, unpack.Options{Split: []string{"jobs", "jobs.build"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build", "env.yml")); err != nil {
		t.Fatalf("deeper split should write jobs/build/env.yml: %v", err)
	}

	for _, name := range []string{"a.yml", "a.yaml"} {
		file = testutil.WriteInput(t, name, "{}\n")
		result, err := unpack.Unpack(context.Background(), withPack(unpack.Options{File: file, Dir: testutil.Dest(t), DryRun: true}))
		if err != nil {
			t.Fatal(err)
		}
		want := "empty map: wrote @" + filepath.Ext(name)
		if !result.EmptyRoot {
			t.Fatalf("%s EmptyRoot = false", name)
		}
		if !strings.Contains(result.Summary(), want) {
			t.Fatalf("%s summary:\n%s", name, result.Summary())
		}
	}

	file = testutil.WriteInput(t, "empty.yml", "{}\n")
	dest = testutil.Dest(t)
	result := unpackTo(t, file, dest, unpack.Options{})
	body, err := os.ReadFile(filepath.Join(dest, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "{}") {
		t.Fatalf("@.yml = %s", body)
	}
	if len(result.Reordered) != 0 {
		t.Fatal("empty root should not be reordered")
	}
}

func TestUnpack_FolderKeyClashCannotTrigger(t *testing.T) {
	file := testutil.WriteInput(t, "a.yml", "foo: 1\nbar:\n  x: 1\n")
	dest := testutil.Dest(t)
	unpackTo(t, file, dest, unpack.Options{})
	_ = packPreserve(t, dest)
}
