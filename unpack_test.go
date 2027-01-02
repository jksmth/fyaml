package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/unpack"
)

func writeUnpackInput(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func unpackDest(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "out")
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

// assertPackBack checks a pack of dest against the source file. It decodes the
// source itself, so it shares no comparison code with Unpack's self-check.
func assertPackBack(t *testing.T, file, dest string) {
	t.Helper()
	// #nosec G304 -- file is a test fixture path
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	packed := packPreserve(t, dest)
	want, got := decodeValue(t, source), decodeValue(t, packed)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("packed values differ\npacked:\n%s\nsource:\n%s", packed, source)
	}
	canonical, err := Pack(context.Background(), PackOptions{Dir: dest, Mode: ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeValue(t, canonical); !reflect.DeepEqual(got, want) {
		t.Fatalf("canonical values differ\npacked:\n%s\nsource:\n%s", canonical, source)
	}
	if got, want := commentTexts(packed), commentTexts(source); !reflect.DeepEqual(got, want) {
		t.Fatalf("comments differ\npacked: %q\nsource: %q", got, want)
	}
}

func decodeValue(t *testing.T, data []byte) any {
	t.Helper()
	docs, err := filetree.DecodeDocuments(data, "test.yml", string(YAMLVersionAuto), nil)
	if err != nil {
		t.Fatalf("decode: %v\n%s", err, data)
	}
	if len(docs) == 0 {
		return nil
	}
	return nodeValue(docs[0])
}

func nodeValue(n *yaml.Node) any {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return nodeValue(n.Alias)
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = nodeValue(n.Content[i+1])
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, child := range n.Content {
			out[i] = nodeValue(child)
		}
		return out
	default:
		return n.Value
	}
}

var commentPattern = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)

func commentTexts(data []byte) []string {
	var out []string
	for _, c := range commentPattern.FindAllString(string(data), -1) {
		out = append(out, strings.TrimSpace(c))
	}
	sort.Strings(out)
	return out
}

func TestUnpack_GoldenRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		split []string
	}{
		{name: "actions", file: "testdata/unpack/actions.yml", split: []string{"jobs"}},
		{name: "commented actions", file: "testdata/unpack/actions-commented.yml", split: []string{"jobs"}},
		{name: "helm", file: "testdata/unpack/helm.yml"},
		{name: "prometheus", file: "testdata/unpack/prometheus.yml"},
		{name: "compose", file: "testdata/unpack/compose.yml", split: []string{"services.*.environment"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dest := unpackDest(t)
			unpackTo(t, tt.file, dest, UnpackOptions{Split: tt.split})
			assertPackBack(t, tt.file, dest)
		})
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
				File: tt.file, Dir: "out", Split: tt.split, DryRun: true,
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

func TestUnpack_CommentedActionsKeepsCommentedJob(t *testing.T) {
	dest := unpackDest(t)
	result := unpackTo(t, "testdata/unpack/actions-commented.yml", dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "kept jobs.lint: has a comment that a file or folder can't hold") {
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

func TestUnpack_HelmAndPrometheusLayout(t *testing.T) {
	helmDest := unpackDest(t)
	helm := unpackTo(t, "testdata/unpack/helm.yml", helmDest, UnpackOptions{})
	if _, err := os.Stat(filepath.Join(helmDest, "ingress", "annotations.yml")); err != nil {
		t.Errorf("annotations should split: %v\n%s", err, helm.Summary())
	}
	if _, err := os.Stat(filepath.Join(helmDest, "image.yml")); err == nil {
		t.Fatal("root files merge, so image must not be written as image.yml")
	}

	promDest := unpackDest(t)
	prom := unpackTo(t, "testdata/unpack/prometheus.yml", promDest, UnpackOptions{})
	found := false
	for _, k := range prom.Kept {
		if k.Path == "groups" && k.Reason == UnpackReasonList {
			found = true
		}
	}
	if !found {
		t.Errorf("Kept = %#v, want groups list", prom.Kept)
	}
	if strings.Contains(prom.Summary(), "kept groups: list") {
		t.Errorf("summary should omit an expected list stay:\n%s", prom.Summary())
	}
	entries, err := os.ReadDir(promDest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "@.yml" {
		t.Errorf("want a single @.yml, got %v", entries)
	}
}

func TestUnpack_ComposeEnvironmentTree(t *testing.T) {
	dest := unpackDest(t)
	result := unpackTo(t, "testdata/unpack/compose.yml", dest, UnpackOptions{Split: []string{"services.*.environment"}})
	wantSplits := map[string]string{
		"":                         "services/",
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
			dest := unpackDest(t)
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
			if len(strings.TrimSpace(string(got))) == 0 || !strings.Contains(string(got), "build:") {
				t.Fatalf("packed output:\n%s", got)
			}
		})
	}
}

func TestUnpack_StrictOrderOutsideSplitMaps(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    z: 1\n    a: 2\n")
	dest := unpackDest(t)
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

func TestUnpack_YAMLVersionMatchesPack(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "%YAML 1.2\n---\njobs:\n  build:\n    ok: yes\n")
	dest := unpackDest(t)
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	got := packPreserve(t, dest)
	if !strings.Contains(string(got), "yes") {
		t.Fatalf("YAML 1.2 should keep yes as a string:\n%s", got)
	}
	if result.PackBack.Options.YAMLVersion != YAMLVersionAuto {
		t.Errorf("PackBack version = %q", result.PackBack.Options.YAMLVersion)
	}

	file = writeUnpackInput(t, "b.yml", "%YAML 1.1\n---\njobs:\n  build:\n    a: yes\n    b: y\n")
	dest = unpackDest(t)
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

func TestUnpack_YAML11PlainKeyMatchesPack(t *testing.T) {
	// Pack quotes a file named 0:30.yml under YAML 1.1, so a plain key 0:30
	// cannot become that file without changing when the tree is packed back.
	// Windows does not allow ':' in a file name, so that half runs elsewhere.
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "jobs"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "jobs", "0:30.yml"), []byte("x: 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "jobs", "ok.yml"), []byte("y: 2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		packed, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModePreserve, YAMLVersion: YAMLVersion11})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(packed), "'0:30':") {
			t.Fatalf("pack should quote filename key 0:30 under YAML 1.1:\n%s", packed)
		}
	}

	file := writeUnpackInput(t, "in.yml", "jobs:\n  0:30:\n    x: 1\n  ok:\n    y: 2\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: unpackDest(t), Split: []string{"jobs"}, DryRun: true, YAMLVersion: YAMLVersion11,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "kept jobs.0:30: a file name would quote this key"
	if runtime.GOOS == "windows" {
		// ':' cannot be a Windows file name, so unpack keeps the key for that reason.
		want = "kept jobs.0:30: unsafe file name on Windows"
	}
	if !strings.Contains(result.Summary(), want) {
		t.Fatalf("unpack should keep plain key 0:30, matching pack:\n%s", result.Summary())
	}
}

func TestUnpack_CRLFKeepsComments(t *testing.T) {
	body := "# CI workflow\r\nname: CI\r\njobs:\r\n  build:\r\n    x: 1\r\n"
	file := writeUnpackInput(t, "crlf.yml", body)
	dest := unpackDest(t)
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	packed := packPreserve(t, dest)
	if !strings.Contains(string(packed), "# CI workflow") {
		t.Fatalf("CRLF input lost the first comment:\n%s", packed)
	}
}

func TestUnpack_IncludeDirectiveMatchesPack(t *testing.T) {
	spaced := writeUnpackInput(t, "spaced.yml", "jobs:\n  build:\n    cmd: echo << include(script.sh) >>\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: spaced, Dir: unpackDest(t), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatalf("spaced include directive should unpack: %v", err)
	}
	if strings.Join(result.PackBack.Flags, " ") != "-m preserve --includes=false" {
		t.Fatalf("flags = %v, want --includes=false", result.PackBack.Flags)
	}

	partial := writeUnpackInput(t, "partial.yml", "jobs:\n  build:\n    note: see <<include(\n")
	result, err = Unpack(context.Background(), UnpackOptions{
		File: partial, Dir: unpackDest(t), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatalf("incomplete include text should unpack: %v", err)
	}
	if strings.Join(result.PackBack.Flags, " ") != "-m preserve" {
		t.Fatalf("flags = %v, want no --includes=false", result.PackBack.Flags)
	}
}

func TestUnpack_SelfCheckWarningsStayOnInput(t *testing.T) {
	empty := writeUnpackInput(t, "empty.yml", "{}\n")
	var emptyLog testLogger
	if _, err := Unpack(context.Background(), UnpackOptions{
		File: empty, Dir: unpackDest(t), DryRun: true, Logger: &emptyLog,
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(emptyLog.String(), "fyaml-unpack-") || strings.Contains(emptyLog.String(), "no YAML/JSON files found") {
		t.Errorf("self-check warning leaked:\n%s", emptyLog.String())
	}

	file := writeUnpackInput(t, "v11.yml", "yes: 1\njobs:\n  build:\n    x: 1\n")
	var log testLogger
	if _, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: unpackDest(t), Split: []string{"jobs"}, DryRun: true,
		YAMLVersion: YAMLVersion11, Logger: &log,
	}); err != nil {
		t.Fatal(err)
	}
	got := log.String()
	if strings.Count(got, "is read as boolean true under YAML 1.1") != 1 {
		t.Errorf("YAML 1.1 warning should appear once, got:\n%s", got)
	}
	if !strings.Contains(got, "document 1 read as YAML 1.1") {
		t.Errorf("debug should report the YAML 1.1 document:\n%s", got)
	}
	if !strings.Contains(got, "v11.yml") {
		t.Errorf("warning should name the input:\n%s", got)
	}
	if strings.Contains(got, "@.yml") || strings.Contains(got, "fyaml-unpack-") {
		t.Errorf("warning leaked a self-check path:\n%s", got)
	}
}

func TestUnpack_SelfCheckFailureHook(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  test:\n    y: 2\n")
	dest := unpackDest(t)
	unpack.SetAfterTempWrite(func(tempDir string) {
		_ = os.WriteFile(filepath.Join(tempDir, "jobs", "build.yml"), []byte("x: 99\n"), 0o600)
	})
	t.Cleanup(func() { unpack.SetAfterTempWrite(nil) })
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}})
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

func TestUnpack_CanceledDuringSelfCheck(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	unpack.SetAfterTempWrite(func(string) { cancel() })
	t.Cleanup(func() { unpack.SetAfterTempWrite(nil) })

	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	_, err := Unpack(ctx, UnpackOptions{File: file, Dir: unpackDest(t)})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("err = %v, want only context.Canceled", err)
	}
}
