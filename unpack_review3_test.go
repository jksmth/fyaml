package fyaml

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestUnpack_AliasChainLongerThan64(t *testing.T) {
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
	file := writeUnpackInput(t, "chain.yml", b.String())
	dest := filepath.Join(t.TempDir(), "out")
	result := unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "aaa.yml")); err != nil {
		t.Fatalf("alias user should still split: %v\n%s", err, result.Summary())
	}
	got := packPreserve(t, dest)
	want := preserveRender(t, file)
	if string(got) != string(want) && !preserveEqualSplitOrder(got, want, allowedReorderPaths(result), YAMLVersionAuto) {
		t.Fatalf("pack-back mismatch\npacked:\n%s\nexpected:\n%s", got, want)
	}
}

func TestUnpack_ForceRollbackKeepsMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "direct")
	if err := os.MkdirAll(filepath.Join(dir, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "@.yml")
	if err := os.WriteFile(path, []byte("name: old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writeUnpackTree(dir, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"jobs/build.yml": []byte("x: 1\n"),
	}, true)
	if err == nil {
		t.Fatal("write onto a directory should fail")
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != 0o644 || after.Mode().Perm() != before.Mode().Perm() {
		t.Fatalf("restored mode = %v, want 0644", after.Mode().Perm())
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "name: old\n" {
		t.Fatalf("restored body = %s", body)
	}
}

func TestUnpack_RefuseFIFODestination(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(filepath.Join(dest, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dest, "jobs", "build.yml")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true})
	if err == nil {
		t.Fatal("FIFO destination should fail")
	}
	if !strings.Contains(err.Error(), "jobs/build.yml") || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("error = %v", err)
	}
	info, statErr := os.Lstat(fifo)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatal("FIFO was replaced")
	}

	_, err = Unpack(context.Background(), UnpackOptions{File: file, Dir: dest, Split: []string{"jobs"}, Force: true, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("dry-run should report the same FIFO error, got %v", err)
	}
}

func TestUnpack_LeftoverTempNameDoesNotCollide(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  build:\n    x: 1\n")
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, ".unpack-1"), []byte("crash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unpackTo(t, file, dest, UnpackOptions{Split: []string{"jobs"}, Force: true})
	if _, err := os.Stat(filepath.Join(dest, "jobs", "build.yml")); err != nil {
		t.Fatalf("unpack failed beside a leftover temp name: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dest, ".unpack-1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "crash\n" {
		t.Fatalf("leftover temp was replaced: %s", body)
	}
}

func TestUnpack_StagedWriteSyncs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if _, err := writeUnpackTree(dir, map[string][]byte{"@.yml": []byte("name: CI\n")}, false); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "@.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "name: CI\n" {
		t.Fatalf("wrote %q", body)
	}
}

func TestUnpack_ExistingDirNotRemovedOnRollback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "direct")
	if err := os.MkdirAll(filepath.Join(dir, "jobs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "jobs", "build.yml"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err := writeUnpackTree(dir, map[string][]byte{
		"@.yml":          []byte("name: CI\n"),
		"jobs/test.yml":  []byte("y: 2\n"),
		"jobs/build.yml": []byte("x: 1\n"),
	}, true)
	if err == nil {
		t.Fatal("write onto a directory should fail")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "jobs")); statErr != nil {
		t.Fatal("rollback removed a directory this run did not create")
	}
}

func TestUnpack_RootAliasMessageNamesKey(t *testing.T) {
	file := writeUnpackInput(t, "a.yml", "jobs:\n  zzz:\n    def: &perm\n      x: 1\nuse: *perm\n")
	result, err := Unpack(context.Background(), UnpackOptions{
		File: file, Dir: filepath.Join(t.TempDir(), "out"), Split: []string{"jobs"}, DryRun: true,
	})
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
}

func TestUnpack_ParseErrorDocumented(t *testing.T) {
	body, err := os.ReadFile("docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "unreadable as YAML") {
		t.Fatal("docs/api.md should list parse errors under ErrUnpackUnsupportedInput")
	}
}
