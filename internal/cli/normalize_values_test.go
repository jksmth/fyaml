package cli

import (
	"strings"
	"testing"
)

func TestNormalizeValuesFlag(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{"a.yml": "permissions: 0755\nratio: 1.10\nwhen: 2026-12-31\n"}, nil)

	stdout, _, err := execRoot(t, []string{dir})
	if err != nil {
		t.Fatalf("default pack: %v", err)
	}
	if want := "permissions: 0755\nratio: 1.10\nwhen: 2026-12-31\n"; stdout != want {
		t.Fatalf("default stdout = %q, want %q", stdout, want)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{dir, "--normalize-values"})
	if err != nil {
		t.Fatalf("normalize pack: %v", err)
	}
	if want := "permissions: 493\nratio: 1.1\nwhen: 2026-12-31T00:00:00Z\n"; stdout != want {
		t.Fatalf("normalized stdout = %q, want %q", stdout, want)
	}

	resetPackFlags(t)
	_, _, err = execRoot(t, []string{dir, "--normalize-values", "--mode", "preserve"})
	if err == nil || !strings.Contains(err.Error(), "--normalize-values cannot be used with --mode preserve") {
		t.Fatalf("preserve error = %v", err)
	}

	resetPackFlags(t)
	stdout, _, err = execRoot(t, []string{dir, "--format", "json", "--normalize-values"})
	if err != nil {
		t.Fatalf("json pack: %v", err)
	}
	if !strings.Contains(stdout, `"permissions": 493`) {
		t.Fatalf("JSON should still convert values, got %s", stdout)
	}
}

func TestNormalizeValuesHelp(t *testing.T) {
	flag := rootCmd.Flags().Lookup("normalize-values")
	if flag == nil {
		t.Fatal("normalize-values flag is missing")
	}
	if flag.DefValue != "false" {
		t.Errorf("default = %q, want false", flag.DefValue)
	}
	if !strings.Contains(flag.Usage, "as written") {
		t.Errorf("help %q should say values stay as written by default", flag.Usage)
	}
}
