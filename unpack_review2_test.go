package fyaml

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnpack_ForceSelfCheckIncludesFileSymlinks(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "payload.txt"), []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("payload.txt", filepath.Join(dest, "extra.yml")); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("loadable leftover symlink should fail self-check, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "jobs")); statErr == nil {
		t.Fatal("failed force unpack wrote planned files")
	}

	outside := filepath.Join(t.TempDir(), "outside.yml")
	if err := os.WriteFile(outside, []byte("extra: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest2 := filepath.Join(t.TempDir(), "out2")
	if err := os.MkdirAll(dest2, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest2, "extra.yml")); err != nil {
		t.Fatal(err)
	}
	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest2, Split: []string{"jobs"}, Force: true})
	if err == nil {
		t.Fatal("outside-pointing leftover symlink should fail")
	}
	if !errors.Is(err, ErrUnpackSelfCheck) {
		t.Fatalf("outside symlink error = %v, want ErrUnpackSelfCheck", err)
	}
}

func TestUnpack_ForceRefusesDestinationSymlink(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	outside := t.TempDir()
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "jobs")); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if err == nil {
		t.Fatal("symlinked destination directory should fail")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Errorf("error should name the symlink: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "build.yml")); statErr == nil {
		t.Fatal("unpack wrote through a destination directory symlink")
	}

	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("dry-run should report the same symlink error, got %v", err)
	}
}

func TestUnpack_UnmatchedNestedSplit(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		split []string
		want  string
	}{
		{name: "missing", body: "jobs:\n  build:\n    x: 1\n", split: []string{"jobs.missing"}, want: "jobs.missing"},
		{name: "environment", body: "services:\n  web:\n    image: nginx\n", split: []string{"services.*.environment"}, want: "services.*.environment"},
		{name: "star scalar", body: "jobs: ci\n", split: []string{"jobs.*"}, want: "jobs.*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := writeUnpackInput(t, tt.name+".yml", tt.body)
			dest := filepath.Join(t.TempDir(), "out")
			_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: tt.split})
			if !errors.Is(err, ErrSplitPathUnmatched) {
				t.Fatalf("error = %v, want ErrSplitPathUnmatched", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q missing %q", err, tt.want)
			}
			if _, statErr := os.Stat(dest); statErr == nil {
				t.Fatal("unmatched split wrote the destination")
			}
		})
	}
}

func TestUnpack_PackedOrderUsesPackSort(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  name: ci\n  1build:\n    x: 1\n  lint:\n    y: 2\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("Reordered = %v, want [jobs]", result.Reordered)
	}

	file = writeUnpackInput(t, "dash.yml", "jobs:\n  name: ci\n  -build:\n    x: 1\n  lint:\n    y: 2\n")
	result, err = Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "dash"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("dash key Reordered = %v, want [jobs]", result.Reordered)
	}

	file = writeUnpackInput(t, "under.yml", "jobs:\n  _keep: 1\n  lint:\n    y: 2\n")
	result, err = Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "under"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 0 {
		t.Fatalf("underscore key should pack after @: Reordered = %v", result.Reordered)
	}

	file = writeUnpackInput(t, "ordered.yml", "jobs:\n  build:\n    x: 1\n  lint:\n    y: 2\n")
	result, err = Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "ordered"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Reordered) != 0 || result.RootReordered {
		t.Fatalf("already ordered split should not report reorder: root=%v nested=%v", result.RootReordered, result.Reordered)
	}
}

func TestUnpack_CrossFileAliasKeepsAnchor(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  zzz:\n    def: &perm\n      x: 1\n  aaa:\n    use: *perm\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if !strings.Contains(result.Summary(), "kept jobs.zzz:") || !strings.Contains(result.Summary(), "jobs.aaa") {
		t.Fatalf("anchor entry should stay in the parent:\n%s", result.Summary())
	}
	found := false
	for _, k := range result.Kept {
		if k.Path == "jobs.zzz" && k.Reason == UnpackReasonAnchor {
			found = true
			if !strings.Contains(k.Message, "jobs.aaa") {
				t.Errorf("message = %q", k.Message)
			}
		}
	}
	if !found {
		t.Fatalf("Kept = %#v", result.Kept)
	}
	if _, err := os.Stat(filepath.Join(dest, "jobs", "aaa.yml")); err != nil {
		t.Fatalf("alias user should still split: %v\n%s", err, result.Summary())
	}
	got := packPreserve(t, dest)
	want := preserveRender(t, file)
	if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
		t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
	}
}

func TestUnpack_FileNameLengthIncludesExtension(t *testing.T) {
	for _, n := range []int{252, 253, 254, 255} {
		key := strings.Repeat("a", n)
		file := writeUnpackInput(t, "long.yml", "jobs:\n  "+key+":\n    x: 1\n  ok:\n    y: 2\n")
		result, err := Unpack(context.Background(), UnpackOptions{
			File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
		})
		if err != nil {
			t.Fatalf("%d-byte key: %v", n, err)
		}
		if !strings.Contains(result.Summary(), "kept jobs."+key) {
			t.Errorf("%d-byte .yml key should stay:\n%s", n, result.Summary())
		}
	}
	key := strings.Repeat("b", 251)
	file := writeUnpackInput(t, "ok.yml", "jobs:\n  "+key+":\n    x: 1\n")
	dest := filepath.Join(t.TempDir(), "ok")
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", key+".yml")); err != nil {
		t.Fatalf("251-byte .yml key should split: %v", err)
	}

	file = writeUnpackInput(t, "long.yaml", "jobs:\n  "+key+":\n    x: 1\n  ok:\n    y: 2\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "yaml"), Split: []string{"jobs"}, DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Summary(), "kept jobs."+key) {
		t.Errorf("251-byte .yaml key should stay:\n%s", result.Summary())
	}
}

func TestUnpack_RootTagFallbackRebuildsResult(t *testing.T) {
	file := writeUnpackInput(t, "tag.yml", "!Root\njobs:\n  build:\n    x: 1\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary()
	if strings.Contains(summary, "split jobs into") {
		t.Fatalf("fallback left a false split:\n%s", summary)
	}
	if result.RootReordered {
		t.Fatalf("fallback left a false RootReordered:\n%s", summary)
	}
	if len(result.Splits) != 0 {
		t.Fatalf("Splits = %#v", result.Splits)
	}
}

func TestUnpack_ForceRollbackRestoresOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "direct")
	if err := os.MkdirAll(filepath.Join(dir, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "@.yml"), []byte("name: old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = writeUnpackTree(dir, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"jobs/build.yml": []byte("x: 1\n"),
		"jobs/test.yml":  []byte("y: 2\n"),
	}, true)
	if err == nil {
		t.Fatal("write onto a directory should fail")
	}
	body, readErr := os.ReadFile(filepath.Join(dir, "@.yml"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != "name: old\n" {
		t.Fatalf("rollback did not restore overwritten @.yml: %s", body)
	}
	after, err := os.Stat(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("rollback changed mode from %v to %v", before.Mode().Perm(), after.Mode().Perm())
	}
}

func TestUnpack_RoundTripUsesReportedReorders(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  lint:\n    y: 2\n  build:\n    x: 1\n")
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if len(result.Reordered) != 1 || result.Reordered[0] != "jobs" {
		t.Fatalf("Reordered = %v, want [jobs]", result.Reordered)
	}
	got := packPreserve(t, dest)
	want := preserveRender(t, file)
	if string(got) == string(want) {
		t.Fatal("packed order should differ so the reorder report is required")
	}
	if !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
		t.Fatalf("split-map compare failed\npacked:\n%s\nexpected:\n%s", got, want)
	}
	if preserveEqualSplitOrder(got, want, map[string]bool{}, YAMLVersionAuto) {
		t.Fatal("strict compare should fail when a reported reorder changed key order")
	}
}

func TestUnpack_EmptyRootYAMLName(t *testing.T) {
	file := writeUnpackInput(t, "a.yaml", "{}\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Summary(), "empty map: wrote @.yaml") {
		t.Fatalf("summary:\n%s", result.Summary())
	}
	if strings.Contains(result.Summary(), "@.yml") {
		t.Fatalf("summary hard-coded @.yml:\n%s", result.Summary())
	}
}

func TestUnpack_DryRunDestinationChecks(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	asFile := filepath.Join(t.TempDir(), "dest")
	if err := os.WriteFile(asFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: asFile, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("dry-run dest file: %v", err)
	}
}

func TestUnpack_ResultSlicesAndLeftInPlace(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "name: ci\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), DryRun: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Files == nil || result.Splits == nil || result.Kept == nil || result.Reordered == nil || result.Overwritten == nil || result.LeftInPlace == nil {
		t.Fatalf("nil slice field: %#v", result)
	}

	dest := filepath.Join(t.TempDir(), "force")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "readme.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	jobs := writeUnpackInput(t, "jobs.yml", "jobs:\n  build:\n    x: 1\n")
	forced := unpackTo(t, jobs, dest, UnpackOptions{Split: []string{"jobs"}, Force: true})
	if len(forced.LeftInPlace) != 1 || forced.LeftInPlace[0] != "readme.txt" {
		t.Fatalf("LeftInPlace = %v", forced.LeftInPlace)
	}
}

func TestUnpack_VerbosePlanDebug(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n  name: ci\n")
	var log captureLogger
	if _, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true, Logger: &log,
	}); err != nil {
		t.Fatal(err)
	}
	got := log.b.String()
	if !strings.Contains(got, "split jobs into") {
		t.Fatalf("debug missing split:\n%s", got)
	}
	if !strings.Contains(got, "kept jobs.name:") {
		t.Fatalf("debug missing keep:\n%s", got)
	}
}

func TestUnpack_ParseErrorWrapsUnsupportedInput(t *testing.T) {
	file := writeUnpackInput(t, "bad.yml", "a: [\n")
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: filepath.Join(t.TempDir(), "out")})
	if !errors.Is(err, ErrUnpackUnsupportedInput) {
		t.Fatalf("error = %v, want ErrUnpackUnsupportedInput", err)
	}
	if !strings.Contains(err.Error(), "failed to parse") {
		t.Errorf("error = %v", err)
	}
}

func TestUnpack_NoClobberWithoutForce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "@.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("new: true\n")}, false)
	if err == nil {
		t.Fatal("write without force should not clobber an existing file")
	}
	if !strings.Contains(err.Error(), "@.yml") {
		t.Fatalf("exists error should name the file: %v", err)
	}
	body, readErr := os.ReadFile(filepath.Join(dir, "@.yml"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != "old: true\n" {
		t.Fatalf("existing file was overwritten: %s", body)
	}
}

func TestUnpack_NoClobberLinkFallback(t *testing.T) {
	unpackLink = func(root *os.Root, oldname, newname string) error {
		return &os.LinkError{Op: "link", Old: oldname, New: newname, Err: os.ErrPermission}
	}
	t.Cleanup(func() { unpackLink = nil })

	dir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("new: true\n")}, false); err != nil {
		t.Fatalf("fallback placement: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "new: true\n" {
		t.Fatalf("fallback wrote %q", body)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "@.yml" {
		t.Fatalf("fallback left extra files: %v", entries)
	}

	if err := os.WriteFile(filepath.Join(dir, "@.yml"), []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("again: true\n")}, false)
	if err == nil {
		t.Fatal("fallback should still refuse an existing file")
	}
	if !strings.Contains(err.Error(), "@.yml") {
		t.Fatalf("fallback exists error should name the file: %v", err)
	}
	body, err = os.ReadFile(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "old: true\n" {
		t.Fatalf("fallback overwritten an existing file: %s", body)
	}
}
