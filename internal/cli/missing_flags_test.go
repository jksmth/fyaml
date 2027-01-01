package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestIncludesHelpMentionsAllForms(t *testing.T) {
	flag := rootCmd.Flags().Lookup("includes")
	if flag == nil {
		t.Fatal("includes flag is missing")
	}
	if flag.DefValue != "true" {
		t.Errorf("includes default = %q, want true", flag.DefValue)
	}
	usage := flag.Usage
	for _, want := range []string{"!include", "!include-text", "<<include(file)>>"} {
		if !strings.Contains(usage, want) {
			t.Errorf("includes help %q missing %s", usage, want)
		}
	}
	for _, want := range []string{"!include", "!include-text", "<<include(file)>>", "--includes=false"} {
		if !strings.Contains(packCmd.Long, want) {
			t.Errorf("pack long help missing %s", want)
		}
	}

	alias := rootCmd.Flags().Lookup("enable-includes")
	if alias == nil {
		t.Fatal("enable-includes alias is missing")
	}
	if alias.Hidden {
		t.Error("enable-includes alias should be visible in help")
	}
	if alias.Deprecated != "" {
		t.Errorf("enable-includes alias is deprecated: %q", alias.Deprecated)
	}
	if alias.Usage != "Alias for --includes" {
		t.Errorf("enable-includes help = %q, want %q", alias.Usage, "Alias for --includes")
	}
}

func TestMissingEnableIncludes_Repro(t *testing.T) {
	restorePackFlags(t)

	tests := []struct {
		name    string
		body    string
		mode    string
		wantOut string
		warn    string
	}{
		{
			name:    "include preserve",
			body:    "x: !include nope.yml\n",
			mode:    "preserve",
			wantOut: "x: !include nope.yml\n",
			warn:    "!include at m.yml:",
		},
		{
			name:    "include canonical",
			body:    "x: !include nope.yml\n",
			mode:    "canonical",
			wantOut: "x: !include nope.yml\n",
			warn:    "!include at m.yml:",
		},
		{
			name:    "include-text preserve",
			body:    "x: !include-text nope.txt\n",
			mode:    "preserve",
			wantOut: "x: !include-text nope.txt\n",
			warn:    "!include-text at m.yml:",
		},
		{
			name:    "include-text canonical",
			body:    "x: !include-text nope.txt\n",
			mode:    "canonical",
			wantOut: "x: !include-text nope.txt\n",
			warn:    "!include-text at m.yml:",
		},
		{
			name:    "directive preserve",
			body:    "x: <<include(nope.txt)>>\n",
			mode:    "preserve",
			wantOut: "x: <<include(nope.txt)>>\n",
			warn:    "<<include()>> at m.yml:",
		},
		{
			name:    "directive canonical",
			body:    "x: <<include(nope.txt)>>\n",
			mode:    "canonical",
			wantOut: "x: <<include(nope.txt)>>\n",
			warn:    "<<include()>> at m.yml:",
		},
		{
			name:    "embedded preserve",
			body:    "x: echo <<include(nope.txt)>>\n",
			mode:    "preserve",
			wantOut: "x: echo <<include(nope.txt)>>\n",
			warn:    "<<include()>> at m.yml:",
		},
		{
			name:    "embedded canonical",
			body:    "x: echo <<include(nope.txt)>>\n",
			mode:    "canonical",
			wantOut: "x: echo <<include(nope.txt)>>\n",
			warn:    "<<include()>> at m.yml:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, map[string]string{"m.yml": tt.body}, nil)
			stdout, stderr, err := execRoot(t, []string{dir, "--mode", tt.mode, "--includes=false"})
			if err != nil {
				t.Fatalf("exit error = %v, want success", err)
			}
			if stdout != tt.wantOut {
				t.Fatalf("stdout = %q, want %q", stdout, tt.wantOut)
			}
			if tt.warn == "" {
				if strings.Contains(stderr, "--includes") {
					t.Fatalf("unexpected include warning:\n%s", stderr)
				}
				return
			}
			if !strings.Contains(stderr, tt.warn) || !strings.Contains(stderr, "requires --includes to process it") {
				t.Fatalf("stderr = %q, want warning %s", stderr, tt.warn)
			}
			if strings.Count(stderr, "[WARN]") != 1 {
				t.Fatalf("warning count = %d\n%s", strings.Count(stderr, "[WARN]"), stderr)
			}
		})
	}
}

func TestDefaultEnableIncludes_Repro(t *testing.T) {
	restorePackFlags(t)

	dir := createTestDir(t, map[string]string{
		"shared.yml":  "timeout: 30\n",
		"script.sh":   "echo hi\n",
		"include.yml": "config: !include shared.yml\n",
		"text.yml":    "command: !include-text script.sh\n",
		"circ.yml":    "run: <<include(script.sh)>>\n",
	}, nil)

	stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve"})
	if err != nil {
		t.Fatalf("default pack: %v\n%s", err, stderr)
	}
	if strings.Contains(stdout, "!include") || strings.Contains(stdout, "<<include") {
		t.Fatalf("default pack left includes unresolved:\n%s", stdout)
	}
	if !strings.Contains(stdout, "timeout: 30") || !strings.Contains(stdout, "echo hi") {
		t.Fatalf("default pack missing included content:\n%s", stdout)
	}
	if strings.Contains(stderr, "--includes") {
		t.Fatalf("default pack warned about includes:\n%s", stderr)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--mode", "preserve", "--includes=false"})
	if err != nil {
		t.Fatalf("includes off: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "!include shared.yml") || !strings.Contains(stdout, "!include-text script.sh") || !strings.Contains(stdout, "<<include(script.sh)>>") {
		t.Fatalf("--includes=false should leave all three forms unresolved:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--mode", "preserve", "--enable-includes=false"})
	if err != nil {
		t.Fatalf("alias includes off: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "!include shared.yml") || !strings.Contains(stdout, "!include-text script.sh") || !strings.Contains(stdout, "<<include(script.sh)>>") {
		t.Fatalf("--enable-includes=false should leave all three forms unresolved:\n%s", stdout)
	}
}

func TestIncludesAliasConflict(t *testing.T) {
	restorePackFlags(t)

	dir := createTestDir(t, map[string]string{
		"shared.yml":  "timeout: 30\n",
		"include.yml": "config: !include shared.yml\n",
	}, nil)

	_, _, err := execRoot(t, []string{dir, "--includes=false", "--enable-includes=true"})
	if err == nil {
		t.Fatal("expected an error when --includes and --enable-includes disagree")
	}
	if !strings.Contains(err.Error(), "--includes and --enable-includes are set to different values") {
		t.Fatalf("error = %v, want conflicting includes flags", err)
	}

	_, _, err = execRoot(t, []string{dir, "--includes=true", "--enable-includes=false"})
	if err == nil {
		t.Fatal("expected an error when --includes and --enable-includes disagree")
	}
	if !strings.Contains(err.Error(), "--includes and --enable-includes are set to different values") {
		t.Fatalf("error = %v, want conflicting includes flags", err)
	}

	stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve", "--includes=false", "--enable-includes=false"})
	if err != nil {
		t.Fatalf("matching off flags: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "!include shared.yml") {
		t.Fatalf("matching --includes=false flags should leave the include unresolved:\n%s", stdout)
	}

	stdout, stderr, err = execRoot(t, []string{dir, "--mode", "preserve", "--includes=true", "--enable-includes=true"})
	if err != nil {
		t.Fatalf("matching on flags: %v\n%s", err, stderr)
	}
	if !strings.Contains(stdout, "timeout: 30") || strings.Contains(stdout, "!include") {
		t.Fatalf("matching --includes=true flags should process the include:\n%s", stdout)
	}
}

func TestDefaultIncludesStayInChroot(t *testing.T) {
	restorePackFlags(t)

	root := t.TempDir()
	pack := filepath.Join(root, "pack")
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.yml"), []byte("secret: leaked\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "app.yml"), []byte("app: !include ../outside/secret.yml\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, err := execRoot(t, []string{pack})
	if err == nil {
		t.Fatal("expected default includes to stay confined to the pack directory")
	}
	if !strings.Contains(err.Error(), "outside the chroot") {
		t.Fatalf("error = %v, want chroot confinement", err)
	}
}

func TestMissingEnableAnchors_Repro(t *testing.T) {
	restorePackFlags(t)
	dir := createTestDir(t, map[string]string{
		"@anchors.yml":       "defaults: &d\n  timeout: 30\n  retries: 3\n",
		"entities/item1.yml": "item:\n  cfg: *d\n",
	}, nil)

	for _, mode := range []string{"preserve", "canonical"} {
		t.Run(mode, func(t *testing.T) {
			stdout, _, err := execRoot(t, []string{dir, "--mode", mode})
			if err != nil {
				t.Fatalf("default global scope should share the anchor: %v", err)
			}
			if !strings.Contains(stdout, "timeout: 30") {
				t.Fatalf("stdout = %s", stdout)
			}

			_, _, err = execRoot(t, []string{dir, "--mode", mode, "--anchors", "document"})
			if err == nil {
				t.Fatal("expected a non-zero exit")
			}
			const want = `unknown anchor "d" in entities/item1.yml:2:8: it is defined in @anchors.yml; use --anchors folder or --anchors global`
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want it to contain %s", err, want)
			}
			if !strings.Contains(err.Error(), "entities/item1.yml:2:8:") {
				t.Fatalf("error lost the position: %v", err)
			}
		})
	}

	t.Run("anchors on", func(t *testing.T) {
		stdout, stderr, err := execRoot(t, []string{dir, "--mode", "preserve", "--enable-anchors"})
		if err != nil {
			t.Fatalf("anchors on: %v", err)
		}
		if !strings.Contains(stdout, "&d") || !strings.Contains(stdout, "*d") || !strings.Contains(stdout, "timeout: 30") {
			t.Fatalf("stdout = %s", stdout)
		}
		if strings.Contains(stderr, "--anchors") {
			t.Fatalf("stderr = %s", stderr)
		}

		stdout, _, err = execRoot(t, []string{dir, "--mode", "canonical", "--anchors", "global"})
		if err != nil {
			t.Fatalf("anchors on canonical: %v", err)
		}
		if !strings.Contains(stdout, "timeout: 30") || strings.Contains(stdout, "*d") {
			t.Fatalf("stdout = %s", stdout)
		}
	})
}

func execRoot(t *testing.T, args []string) (stdout, stderr string, err error) {
	t.Helper()
	oldStdout, oldStderr := os.Stdout, os.Stderr
	defer func() {
		os.Stdout = oldStdout
		os.Stderr = oldStderr
	}()

	outR, outW, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatalf("stdout pipe: %v", pipeErr)
	}
	errR, errW, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatalf("stderr pipe: %v", pipeErr)
	}
	os.Stdout = outW
	os.Stderr = errW

	resetPackFlags(t)
	rootCmd.SilenceUsage = true
	rootCmd.SilenceErrors = true
	rootCmd.SetArgs(args)
	execErr := rootCmd.Execute()
	_ = outW.Close()
	_ = errW.Close()

	var outBuf, errBuf bytes.Buffer
	if _, copyErr := io.Copy(&outBuf, outR); copyErr != nil {
		t.Fatalf("read stdout: %v", copyErr)
	}
	if _, copyErr := io.Copy(&errBuf, errR); copyErr != nil {
		t.Fatalf("read stderr: %v", copyErr)
	}
	return outBuf.String(), errBuf.String(), execErr
}

func resetPackFlags(t *testing.T) {
	t.Helper()
	set := func(name, value string) {
		setCLIFlag(t, name, value)
	}
	set("dir", "")
	set("output", "")
	set("check", "false")
	set("format", "yaml")
	set("includes", "true")
	set("enable-includes", "true")
	set("anchors", "document")
	set("enable-anchors", "false")
	set("yaml-version", "auto")
	set("convert-booleans", "false")
	set("normalize-values", "false")
	set("verbose", "false")
	set("mode", "canonical")
	set("merge", "shallow")
	set("chroot", "")
	set("indent", "2")
	set("line-width", "0")
	set("quote", "single")
	set("compact-sequences", "true")
	set("indent-lists", "false")
	set("follow-external-symlinks", "false")
	_ = unpackCmd.Flags().Set("dry-run", "false")
	_ = unpackCmd.Flags().Set("force", "false")
	unpackSplit = nil
	unpackDryRun = false
	unpackForce = false
	unpackYAMLVersion = "auto"
	_ = unpackCmd.Flags().Set("yaml-version", "auto")
	if flag := unpackCmd.Flags().Lookup("split"); flag != nil {
		flag.Changed = false
	}
	if flag := unpackCmd.Flags().Lookup("dry-run"); flag != nil {
		flag.Changed = false
	}
	if flag := unpackCmd.Flags().Lookup("force"); flag != nil {
		flag.Changed = false
	}
	set("no-includes", "false")
	set("no-enable-includes", "false")
	set("no-check", "false")
	set("no-convert-booleans", "false")
	set("no-normalize-values", "false")
	set("no-enable-anchors", "false")
	set("no-follow-external-symlinks", "false")
	set("no-compact-sequences", "false")
	set("no-indent-lists", "false")
	set("no-verbose", "false")
	// --version is a local flag. A version test leaves it set, and a later
	// pack would print the version and exit 0.
	if flagErr := rootCmd.Flags().Set("version", "false"); flagErr != nil {
		t.Fatalf("set version: %v", flagErr)
	}
	if flag := rootCmd.Flags().Lookup("help"); flag != nil {
		flag.Changed = false
		_ = flag.Value.Set("false")
	}
	if flag := rootCmd.Flags().Lookup("no-version"); flag != nil {
		if flagErr := rootCmd.Flags().Set("no-version", "false"); flagErr != nil {
			t.Fatalf("set no-version: %v", flagErr)
		}
	}
	clearIncludesFlagChanged()
}

func setCLIFlag(t *testing.T, name, value string) {
	t.Helper()
	_ = rootCmd.PersistentFlags().Set(name, value)
	_ = rootCmd.Flags().Set(name, value)
	_ = packCmd.Flags().Set(name, value)
	_ = unpackCmd.Flags().Set(name, value)
	_ = versionCmd.Flags().Set(name, value)
}

func clearIncludesFlagChanged() {
	for _, name := range []string{
		"includes", "enable-includes", "no-includes", "no-enable-includes",
		"check", "convert-booleans", "yaml-version", "normalize-values", "anchors", "enable-anchors", "follow-external-symlinks",
		"compact-sequences", "indent-lists", "verbose", "no-check", "no-convert-booleans", "no-normalize-values",
		"no-enable-anchors", "no-follow-external-symlinks", "no-compact-sequences", "no-indent-lists",
		"no-verbose", "dir", "output", "format", "mode", "merge", "chroot",
		"indent", "line-width", "quote", "version", "no-version", "help",
	} {
		clearFlagChanged(name)
	}
}

func clearFlagChanged(name string) {
	if flag := rootCmd.PersistentFlags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := rootCmd.Flags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := packCmd.Flags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := packCmd.PersistentFlags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := versionCmd.Flags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := versionCmd.PersistentFlags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := unpackCmd.Flags().Lookup(name); flag != nil {
		flag.Changed = false
	}
	if flag := unpackCmd.PersistentFlags().Lookup(name); flag != nil {
		flag.Changed = false
	}
}

func restorePackFlags(t *testing.T) {
	t.Helper()
	origVerbose := verbose
	origIncludes := includes
	origEnableIncludes := enableIncludes
	origAnchors := enableAnchors
	origAnchorScope := anchors
	origBooleans := convertBooleans
	origYAMLVersion := yamlVersion
	origNormalize := normalizeValues
	origCheck := check
	origCompact := compactSequences
	origIndentLists := indentLists
	origFollow := followExternalSymlinks
	origDir := dir
	origOutput := output
	origFormat := format
	origMode := mode
	origMerge := mergeStrategy
	origChroot := chroot
	origQuote := quote
	origIndent := indent
	origLineWidth := lineWidth
	origSilenceUsage := rootCmd.SilenceUsage
	origSilenceErrors := rootCmd.SilenceErrors
	t.Cleanup(func() {
		verbose = origVerbose
		includes = origIncludes
		enableIncludes = origEnableIncludes
		enableAnchors = origAnchors
		anchors = origAnchorScope
		convertBooleans = origBooleans
		yamlVersion = origYAMLVersion
		normalizeValues = origNormalize
		check = origCheck
		compactSequences = origCompact
		indentLists = origIndentLists
		followExternalSymlinks = origFollow
		dir = origDir
		output = origOutput
		format = origFormat
		mode = origMode
		mergeStrategy = origMerge
		chroot = origChroot
		quote = origQuote
		indent = origIndent
		lineWidth = origLineWidth
		rootCmd.SilenceUsage = origSilenceUsage
		rootCmd.SilenceErrors = origSilenceErrors
		rootCmd.SetArgs(nil)
		set := func(name, value string) {
			setCLIFlag(t, name, value)
		}
		onOff := func(v bool) string {
			if v {
				return "true"
			}
			return "false"
		}
		set("verbose", onOff(origVerbose))
		set("includes", onOff(origIncludes))
		set("enable-includes", onOff(origEnableIncludes))
		clearIncludesFlagChanged()
		set("anchors", origAnchorScope)
		set("enable-anchors", onOff(origAnchors))
		set("convert-booleans", onOff(origBooleans))
		set("yaml-version", origYAMLVersion)
		set("normalize-values", onOff(origNormalize))
		set("check", onOff(origCheck))
		set("compact-sequences", onOff(origCompact))
		set("indent-lists", onOff(origIndentLists))
		set("follow-external-symlinks", onOff(origFollow))
		set("dir", origDir)
		set("output", origOutput)
		set("format", origFormat)
		set("mode", origMode)
		set("merge", origMerge)
		set("chroot", origChroot)
		set("quote", origQuote)
		set("indent", strconv.Itoa(origIndent))
		set("line-width", strconv.Itoa(origLineWidth))
	})
}

func TestCustomTags_JSONWarnsOnStderr(t *testing.T) {
	dir := createTestDir(t, map[string]string{"m.yml": "x: !Ref y\n"}, nil)
	stdout, stderr, err := execRoot(t, []string{dir, "--format", "json"})
	if err != nil {
		t.Fatalf("exit error = %v, want success", err)
	}
	if want := "{\n  \"x\": \"y\"\n}"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if want := "[WARN] !Ref at m.yml:1:4 was dropped because JSON has no tags\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestHideTag_ErrorHasNoPrefix(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "x: !include .h.yml\n", ".h.yml": "x: !hide 1\n"}, nil)
	for _, args := range [][]string{{dir}, {"pack", dir, "--format", "json", "--enable-anchors"}} {
		_, _, err := execRoot(t, args)
		if want := "!hide at .h.yml:1:4: this tag is reserved for a future version of fyaml"; err == nil || err.Error() != want {
			t.Errorf("%v: error = %v, want %s", args, err, want)
		}
	}
}

func TestJSONNonFinite_ErrorHasNoPrefix(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a/x.yml": "i: .inf\n"}, nil)
	_, _, err := execRoot(t, []string{dir, "--format", "json"})
	if want := ".inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
}

func TestFolderKey_ErrorHasNoPrefix(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":    "foo: 1\n",
		"foo/x.yml": "y: 2\n",
	}, nil)
	_, _, err := execRoot(t, []string{dir})
	want := `key "foo" at @a.yml:1:1 is a value, but folder foo/ makes it a map`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
}

func TestPreserveMerge_ErrorHasNoPrefix(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m/@one.yml": "b: one\nc: 3\n",
		"m/@two.yml": "<<: {b: two}\nd: 4\n",
	}, nil)
	_, _, err := execRoot(t, []string{dir, "--mode", "preserve"})
	want := `key "b" merged by << at m/@two.yml:1:1 cannot override the key written at m/@one.yml:1:1 in preserve mode; use canonical mode`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
}
