package fyaml_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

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
		{name: "json", file: "a.json", body: `{"a":1}`, wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "JSON input is not supported"},
		{name: "multi", file: "a.yml", body: "a: 1\n---\nb: 2\n", wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "multi-document input is not supported"},
		{name: "empty", file: "empty.yml", body: "", wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "it is empty"},
		{name: "blank", file: "blank.yml", body: " \n\n", wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "it is empty"},
		{name: "only a comment", file: "comment.yml", body: "# todo\n", wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "it is empty"},
		{name: "parse", file: "bad.yml", body: "a: [\n", wantErr: fyaml.ErrUnpackInvalidYAML, substr: "YAML/JSON syntax error"},
		{name: "hide", file: "hide.yml", body: "a: !hide 1\n", wantErr: fyaml.ErrUnpackUnsupportedInput, substr: "!hide"},
		{name: "unmatched", file: "a.yml", body: "a: 1\n", split: []string{"jobs"}, wantErr: fyaml.ErrSplitPathUnmatched, substr: "jobs did not match any key"},
		{name: "nested unmatched", file: "n.yml", body: "jobs:\n  build:\n    x: 1\n", split: []string{"jobs.missing"}, wantErr: fyaml.ErrSplitPathUnmatched, substr: "jobs.missing"},
		{name: "star scalar", file: "s.yml", body: "jobs: ci\n", split: []string{"jobs.*"}, wantErr: fyaml.ErrSplitPathUnmatched, substr: "jobs.*"},
		{name: "list split", file: "g.yml", body: "groups: []\n", split: []string{"groups[name]"}, wantErr: fyaml.ErrInvalidSplitPath, substr: `invalid split path: "groups[name]": splitting lists is not supported yet`},
		{name: "items", file: "i.yml", body: "items: []\n", split: []string{"items[]"}, wantErr: fyaml.ErrInvalidSplitPath, substr: "splitting lists is not supported yet"},
		{name: "bad path", file: "p.yml", body: "a: 1\n", split: []string{"jobs."}, wantErr: fyaml.ErrInvalidSplitPath, substr: "invalid split path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(dir, tt.name+"-"+tt.file)
			if err := os.WriteFile(file, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(dir, tt.name+"-out")
			_, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{File: file, Dir: dest, Split: tt.split})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.substr) {
				t.Errorf("error %q missing %q", err, tt.substr)
			}
			if _, statErr := os.Stat(dest); statErr == nil {
				t.Fatal("failed unpack wrote the destination")
			}
		})
	}

	_, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{Dir: dir})
	if !errors.Is(err, fyaml.ErrFileRequired) {
		t.Errorf("missing file: %v", err)
	}
	_, err = fyaml.Unpack(context.Background(), fyaml.UnpackOptions{File: writeUnpackInput(t, "b.yml", "a: 1\n")})
	if !errors.Is(err, fyaml.ErrDirectoryRequired) {
		t.Errorf("missing dir: %v", err)
	}
	_, err = fyaml.Unpack(context.Background(), fyaml.UnpackOptions{
		File: writeUnpackInput(t, "v.yml", "a: 1\n"), Dir: unpackDest(t), YAMLVersion: "1.3",
	})
	if !errors.Is(err, fyaml.ErrInvalidYAMLVersion) {
		t.Errorf("bad yaml version: %v", err)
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
			dest := unpackDest(t)
			_, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{File: file, Dir: dest})
			if err == nil {
				t.Fatal("top-level list or scalar should fail")
			}
			if !errors.Is(err, fyaml.ErrUnpackUnsupportedInput) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want ErrUnpackUnsupportedInput containing %q", err, tt.want)
			}
			if _, statErr := os.Stat(dest); statErr == nil {
				t.Fatal("top-level list or scalar wrote the destination")
			}
		})
	}
}

func TestUnpack_SummaryQuotesDir(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	for dir, want := range map[string]string{"out": "out", "my out": "'my out'", "it's": `'it'\''s'`} {
		result, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{File: file, Dir: dir, DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		if line := "pack back with: fyaml pack " + want + " -m preserve\n"; !strings.Contains(result.Summary(), line) {
			t.Errorf("summary = %q, want %q", result.Summary(), line)
		}
	}
}

func TestUnpack_StructuredResult(t *testing.T) {
	result, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{
		File: "testdata/unpack/actions.yml", Dir: "out", Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	if result.Files == nil || result.Splits == nil || result.Kept == nil || result.Reordered == nil {
		t.Fatalf("nil slice field: %#v", result)
	}
	if len(result.Splits) != 2 || result.Splits[1].Path != "jobs" || result.Splits[1].Kind != fyaml.UnpackSplitMap {
		t.Fatalf("Splits = %#v", result.Splits)
	}
	if top := result.Splits[0]; top.Path != "" || strings.Join(top.Files, ",") != "jobs/" {
		t.Errorf("top-level split = %#v, want an empty path and jobs/", top)
	}
	if strings.Join(result.Splits[1].Files, ",") != "jobs/build.yml,jobs/lint.yml,jobs/test.yml" {
		t.Errorf("split files = %v", result.Splits[1].Files)
	}
	wantKept := map[string]fyaml.UnpackReason{
		"name":        fyaml.UnpackReasonNotSelected,
		"on":          fyaml.UnpackReasonNotSelected,
		"permissions": fyaml.UnpackReasonNotSelected,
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
	if result.PackBack.Options.Dir != "out" || result.PackBack.Options.Mode != fyaml.ModePreserve {
		t.Errorf("PackBack.Options = %#v", result.PackBack.Options)
	}
	if strings.Join(result.PackBack.Flags, " ") != "-m preserve" {
		t.Errorf("PackBack.Flags = %v", result.PackBack.Flags)
	}
	wantFiles := []string{"@.yml", "jobs/build.yml", "jobs/lint.yml", "jobs/test.yml"}
	if strings.Join(result.Files, ",") != strings.Join(wantFiles, ",") {
		t.Errorf("Files = %v, want %v", result.Files, wantFiles)
	}
	if result.Summary() == "" || result.Tree() == "" || !strings.Contains(result.Tree(), "jobs/") {
		t.Fatalf("Tree and Summary must be rendered from the structured result\n%s\n%s", result.Tree(), result.Summary())
	}
	if strings.Contains(result.Summary(), "enable-anchors") {
		t.Errorf("summary should not ask for --enable-anchors:\n%s", result.Summary())
	}

	helm, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{File: "testdata/unpack/helm.yml", Dir: "out", DryRun: true})
	if err != nil {
		t.Fatalf("helm Unpack: %v", err)
	}
	wantHelm := map[string]fyaml.UnpackReason{
		"replicaCount":    fyaml.UnpackReasonScalar,
		"image":           fyaml.UnpackReasonNoMapChildren,
		"ingress.enabled": fyaml.UnpackReasonScalar,
		"ingress.hosts":   fyaml.UnpackReasonList,
		"service":         fyaml.UnpackReasonNoMapChildren,
	}
	gotHelm := map[string]fyaml.UnpackKept{}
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
		if k.Message == "" {
			t.Errorf("helm kept %s message = %q, want human text", path, k.Message)
		}
	}
}

func TestUnpack_VerbosePlanDebug(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  name: ci\n")
	var log testLogger
	if _, err := fyaml.Unpack(context.Background(), fyaml.UnpackOptions{
		File: file, Dir: unpackDest(t), Split: []string{"jobs"}, DryRun: true, Logger: &log,
	}); err != nil {
		t.Fatal(err)
	}
	got := log.String()
	if !strings.Contains(got, "split jobs into") {
		t.Fatalf("debug missing split:\n%s", got)
	}
	if !strings.Contains(got, "kept jobs.name:") {
		t.Fatalf("debug missing keep:\n%s", got)
	}
}
