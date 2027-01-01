package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnpackCmd_FlagsAreLocal(t *testing.T) {
	for _, name := range []string{"split", "dry-run", "force", "yaml-version"} {
		if unpackCmd.Flags().Lookup(name) == nil {
			t.Errorf("unpack flag %q missing", name)
		}
		if versionCmd.Flags().Lookup(name) != nil {
			t.Errorf("unpack flag %q leaked onto version", name)
		}
		if name == "yaml-version" {
			continue
		}
		if rootCmd.Flags().Lookup(name) != nil {
			t.Errorf("unpack flag %q leaked onto root", name)
		}
		if packCmd.Flags().Lookup(name) != nil {
			t.Errorf("unpack flag %q leaked onto pack", name)
		}
	}
	for _, name := range []string{"mode", "format", "output", "anchors", "includes"} {
		if unpackCmd.Flags().Lookup(name) != nil {
			t.Errorf("pack flag %q leaked onto unpack", name)
		}
	}
}

func TestCLI_UnpackActionsAndDryRun(t *testing.T) {
	restorePackFlags(t)
	src := filepath.Join("..", "..", "testdata", "unpack", "actions.yml")
	dest := filepath.Join(t.TempDir(), "out")
	stdout, stderr, err := execRoot(t, []string{"unpack", src, dest, "--split", "jobs", "--dry-run"})
	if err != nil {
		t.Fatalf("dry-run: %v\n%s", err, stderr)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("dry-run wrote the destination")
	}
	if !strings.Contains(stdout, "jobs/") {
		t.Errorf("dry-run tree missing jobs/:\n%s", stdout)
	}
	if !strings.Contains(stdout, "jobs: keys will be packed in file name order") {
		t.Errorf("summary:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{"unpack", src, dest, "--split", "jobs"})
	if err != nil {
		t.Fatalf("unpack: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "split jobs into") {
		t.Errorf("summary:\n%s", stdout)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "jobs", "build.yml")); statErr != nil {
		t.Errorf("missing build.yml: %v", statErr)
	}
}

func TestCLI_UnpackRejectsPackFlags(t *testing.T) {
	restorePackFlags(t)
	src := filepath.Join("..", "..", "testdata", "unpack", "actions.yml")
	_, _, err := execRoot(t, []string{"unpack", src, t.TempDir(), "--mode", "preserve"})
	if err == nil {
		t.Fatal("unpack --mode should fail")
	}
	if !strings.Contains(err.Error(), "unknown flag") && !strings.Contains(err.Error(), "mode") {
		t.Errorf("error = %v", err)
	}
}

func TestCLI_UnpackTopLevelListRejected(t *testing.T) {
	restorePackFlags(t)
	src := filepath.Join(t.TempDir(), "list.yml")
	if err := os.WriteFile(src, []byte("- a\n- b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out")
	_, _, err := execRoot(t, []string{"unpack", src, dest})
	if err == nil {
		t.Fatal("top-level list should fail")
	}
	want := "cannot unpack " + src + ": the top level is a list, and fyaml folders need a map at the top"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("top-level list wrote the destination")
	}
}

func TestCLI_UnpackYAMLVersion(t *testing.T) {
	restorePackFlags(t)
	src := filepath.Join(t.TempDir(), "in.yml")
	if err := os.WriteFile(src, []byte("%YAML 1.1\n---\njobs:\n  build:\n    flag: yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out")
	stdout, stderr, err := execRoot(t, []string{"unpack", src, dest, "--split", "jobs", "--yaml-version", "1.1"})
	if err != nil {
		t.Fatalf("unpack: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "--yaml-version 1.1") {
		t.Errorf("summary:\n%s", stdout)
	}
	flag := unpackCmd.Flags().Lookup("split")
	if flag == nil || !strings.Contains(flag.Usage, "config[") {
		t.Errorf("short split help should mention the quoted-key form: %#v", flag)
	}
}

func TestCLI_UnpackListSplitRejected(t *testing.T) {
	restorePackFlags(t)
	src := filepath.Join("..", "..", "testdata", "unpack", "prometheus.yml")
	_, _, err := execRoot(t, []string{"unpack", src, t.TempDir(), "--split", "groups[name]"})
	if err == nil {
		t.Fatal("list split should fail")
	}
	if !strings.Contains(err.Error(), "list splitting is not supported yet") || !strings.Contains(err.Error(), "#137") {
		t.Errorf("error = %v", err)
	}
}
