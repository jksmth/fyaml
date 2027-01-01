package cli

import (
	"strings"
	"testing"
)

func TestCLI_DefaultCompactSequencesAndSingleQuotes(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"items.yml":  "items:\n  - name: first\n",
		"dir/no.yml": "flag: no\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{dir})
	if err != nil {
		t.Fatalf("default pack: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n- name: first\n") {
		t.Errorf("default output should use compact sequences, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "  'no':\n") {
		t.Errorf("default output should quote added keys with single quotes, got:\n%s", stdout)
	}
}

func TestCLI_IndentLists(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"items.yml": "items:\n  - name: first\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{dir, "--indent-lists"})
	if err != nil {
		t.Fatalf("--indent-lists: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n  - name: first\n") {
		t.Errorf("--indent-lists should indent sequences, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--compact-sequences=false"})
	if err != nil {
		t.Fatalf("--compact-sequences=false: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n  - name: first\n") {
		t.Errorf("--compact-sequences=false should indent sequences, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--no-compact-sequences"})
	if err != nil {
		t.Fatalf("--no-compact-sequences: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n  - name: first\n") {
		t.Errorf("--no-compact-sequences should indent sequences, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--compact-sequences"})
	if err != nil {
		t.Fatalf("--compact-sequences: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n- name: first\n") {
		t.Errorf("--compact-sequences should keep compact sequences, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--no-indent-lists"})
	if err != nil {
		t.Fatalf("--no-indent-lists: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n- name: first\n") {
		t.Errorf("--no-indent-lists should keep compact sequences, got:\n%s", stdout)
	}
}

func TestCLI_IndentListsAliasConflict(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"items.yml": "items:\n  - name: first\n",
	}, nil)

	_, _, err := execRoot(t, []string{dir, "--indent-lists", "--compact-sequences"})
	if err == nil {
		t.Fatal("--indent-lists with --compact-sequences should fail")
	}
	if !strings.Contains(err.Error(), "--indent-lists and --compact-sequences are set to different values") {
		t.Errorf("conflict error = %v", err)
	}

	_, _, err = execRoot(t, []string{dir, "--no-indent-lists", "--compact-sequences=false"})
	if err == nil {
		t.Fatal("--no-indent-lists with --compact-sequences=false should fail")
	}

	stdout, stderr, err := execRoot(t, []string{dir, "--indent-lists", "--compact-sequences=false"})
	if err != nil {
		t.Fatalf("agreeing flags should succeed: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n  - name: first\n") {
		t.Errorf("agreeing indent flags should indent sequences, got:\n%s", stdout)
	}
}

func TestCLI_QuoteLegacyAndDouble(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"dir/no.yml": "flag: no\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{dir, "--quote", "legacy"})
	if err != nil {
		t.Fatalf("--quote legacy: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "  \"no\":\n") {
		t.Errorf("--quote legacy should use double quotes for added keys, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--quote", "double"})
	if err != nil {
		t.Fatalf("--quote double: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "  \"no\":\n") {
		t.Errorf("--quote double should use double quotes for added keys, got:\n%s", stdout)
	}
}

func TestCLI_StyleFlagsApplyInPreserveMode(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"items.yml":  "items:\n  - name: first\n",
		"dir/no.yml": "flag: no\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve"})
	if err != nil {
		t.Fatalf("preserve default: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n- name: first\n") {
		t.Errorf("preserve mode should use compact sequences by default, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "  'no':\n") {
		t.Errorf("preserve mode should quote filename keys that YAML would misread, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--mode", "preserve", "--quote", "legacy"})
	if err != nil {
		t.Fatalf("preserve --quote legacy: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "  \"no\":\n") {
		t.Errorf("preserve --quote legacy should double-quote filename keys, got:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--mode", "preserve", "--indent-lists"})
	if err != nil {
		t.Fatalf("preserve with --indent-lists: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "items:\n  - name: first\n") {
		t.Errorf("preserve --indent-lists should indent sequences, got:\n%s", stdout)
	}

	emptyDir := createTestDir(t, map[string]string{
		"k.yml":     "k: <<include(empty.txt)>>\n",
		"empty.txt": "",
	}, nil)
	stdout, stderr, err = execRoot(t, []string{emptyDir, "--mode", "preserve"})
	if err != nil {
		t.Fatalf("preserve empty include: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "k: ''\n") {
		t.Errorf("preserve default should quote an added empty string with single quotes, got:\n%s", stdout)
	}
	stdout, stderr, err = execRoot(t, []string{emptyDir, "--mode", "preserve", "--quote", "legacy"})
	if err != nil {
		t.Fatalf("preserve --quote legacy: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "k: \"\"\n") {
		t.Errorf("preserve --quote legacy should quote an added empty string with double quotes, got:\n%s", stdout)
	}
}

func TestCLI_StyleFlagHelp(t *testing.T) {
	indentFlag := rootCmd.Flags().Lookup("indent-lists")
	if indentFlag == nil {
		t.Fatal("indent-lists flag is missing")
	}
	if indentFlag.DefValue != "false" {
		t.Errorf("indent-lists default = %q, want false", indentFlag.DefValue)
	}
	if strings.Contains(strings.ToLower(indentFlag.Usage), "v3") {
		t.Errorf("indent-lists help should not mention history: %q", indentFlag.Usage)
	}

	alias := rootCmd.Flags().Lookup("compact-sequences")
	if alias == nil {
		t.Fatal("compact-sequences flag is missing")
	}
	if alias.DefValue != "true" {
		t.Errorf("compact-sequences default = %q, want true", alias.DefValue)
	}
	if alias.Hidden {
		t.Error("compact-sequences should stay visible in help")
	}
	if !strings.Contains(alias.Usage, "Alias for --indent-lists") {
		t.Errorf("compact-sequences help = %q, want alias description", alias.Usage)
	}
	if strings.Contains(strings.ToLower(alias.Usage), "deprecated") {
		t.Errorf("compact-sequences should not be deprecated: %q", alias.Usage)
	}

	quoteFlag := rootCmd.Flags().Lookup("quote")
	if quoteFlag == nil {
		t.Fatal("quote flag is missing")
	}
	if quoteFlag.DefValue != "single" {
		t.Errorf("quote default = %q, want single", quoteFlag.DefValue)
	}
}
