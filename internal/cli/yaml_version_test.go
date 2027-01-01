package cli

import (
	"strings"
	"testing"
)

func TestCLI_YAMLVersionModes(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"legacy/config.yml": "%YAML 1.1\n---\nenabled: yes\n",
		"plain/config.yml":  "enabled: yes\n",
	}, nil)

	stdout, _, err := execRoot(t, []string{dir})
	if err != nil {
		t.Fatalf("auto: %v", err)
	}
	if !strings.Contains(stdout, "legacy:\n  config:\n    enabled: true\n") || !strings.Contains(stdout, "plain:\n  config:\n    enabled: yes\n") {
		t.Fatalf("auto stdout:\n%s", stdout)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{dir, "--yaml-version", "1.1"})
	if err != nil {
		t.Fatalf("1.1: %v", err)
	}
	if strings.Count(stdout, "enabled: true") != 2 {
		t.Fatalf("1.1 stdout:\n%s", stdout)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{dir, "--yaml-version", "1.2"})
	if err != nil {
		t.Fatalf("1.2: %v", err)
	}
	if strings.Count(stdout, "enabled: yes") != 2 {
		t.Fatalf("1.2 stdout:\n%s", stdout)
	}
}

func TestCLI_ConvertBooleansAlias(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{"plain.yml": "enabled: yes\n"}, nil)

	stdout, _, err := execRoot(t, []string{dir, "--convert-booleans"})
	if err != nil {
		t.Fatalf("alias true: %v", err)
	}
	if !strings.Contains(stdout, "enabled: true") {
		t.Fatalf("alias stdout:\n%s", stdout)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{dir, "--convert-booleans=false"})
	if err != nil {
		t.Fatalf("alias false: %v", err)
	}
	if !strings.Contains(stdout, "enabled: yes") {
		t.Fatalf("alias false stdout:\n%s", stdout)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--yaml-version", "1.1", "--convert-booleans"})
	if err != nil {
		t.Fatalf("matching alias should be accepted: %v", err)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--yaml-version", "auto", "--convert-booleans"})
	if err == nil || !strings.Contains(err.Error(), "different values") {
		t.Fatalf("conflict error = %v", err)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--yaml-version", "1.1", "--no-convert-booleans"})
	if err == nil || !strings.Contains(err.Error(), "different values") {
		t.Fatalf("negated alias conflict = %v", err)
	}
}

func TestCLI_YAMLVersionHelpAndReject(t *testing.T) {
	restorePackFlags(t)
	flag := rootCmd.Flags().Lookup("yaml-version")
	if flag == nil || flag.DefValue != "auto" {
		t.Fatalf("yaml-version default = %#v", flag)
	}
	alias := rootCmd.Flags().Lookup("convert-booleans")
	if alias == nil || !strings.Contains(alias.Usage, "Alias for") {
		t.Fatalf("convert-booleans help = %#v", alias)
	}

	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"}, nil)
	_, _, err := execRoot(t, []string{dir, "--yaml-version="})
	if err == nil {
		t.Fatal("--yaml-version= should fail")
	}
	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--yaml-version", "2.0"})
	if err == nil || !strings.Contains(err.Error(), "auto") {
		t.Fatalf("unknown version error = %v", err)
	}
}
