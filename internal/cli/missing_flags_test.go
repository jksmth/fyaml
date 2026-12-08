package cli

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestEnableIncludesHelpMentionsAllForms(t *testing.T) {
	usage := rootCmd.PersistentFlags().Lookup("enable-includes").Usage
	for _, want := range []string{"!include", "!include-text", "<<include(file)>>"} {
		if !strings.Contains(usage, want) {
			t.Errorf("enable-includes help %q missing %s", usage, want)
		}
	}
	for _, want := range []string{"!include", "!include-text", "<<include(file)>>"} {
		if !strings.Contains(packCmd.Long, want) {
			t.Errorf("pack long help missing %s", want)
		}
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
			wantOut: "x: nope.yml\n",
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
			wantOut: "x: nope.txt\n",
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
			stdout, stderr, err := execRoot(t, []string{dir, "--mode", tt.mode})
			if err != nil {
				t.Fatalf("exit error = %v, want success", err)
			}
			if stdout != tt.wantOut {
				t.Fatalf("stdout = %q, want %q", stdout, tt.wantOut)
			}
			if tt.warn == "" {
				if strings.Contains(stderr, "--enable-includes") {
					t.Fatalf("unexpected include warning:\n%s", stderr)
				}
				return
			}
			if !strings.Contains(stderr, tt.warn) || !strings.Contains(stderr, "requires --enable-includes to process it") {
				t.Fatalf("stderr = %q, want warning %s", stderr, tt.warn)
			}
			if strings.Count(stderr, "[WARN]") != 1 {
				t.Fatalf("warning count = %d\n%s", strings.Count(stderr, "[WARN]"), stderr)
			}
		})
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
			_, _, err := execRoot(t, []string{dir, "--mode", mode})
			if err == nil {
				t.Fatal("expected a non-zero exit")
			}
			const want = `unknown anchor "d" in entities/item1.yml: it is defined in @anchors.yml; cross-file anchors need --enable-anchors`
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
		if strings.Contains(stderr, "--enable-anchors") {
			t.Fatalf("stderr = %s", stderr)
		}

		stdout, _, err = execRoot(t, []string{dir, "--mode", "canonical", "--enable-anchors"})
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
		if flagErr := rootCmd.PersistentFlags().Set(name, value); flagErr != nil {
			t.Fatalf("set %s: %v", name, flagErr)
		}
	}
	set("dir", "")
	set("output", "")
	set("check", "false")
	set("format", "yaml")
	set("enable-includes", "false")
	set("enable-anchors", "false")
	set("convert-booleans", "false")
	set("verbose", "false")
	set("mode", "canonical")
	set("merge", "shallow")
	set("chroot", "")
	set("indent", "2")
	set("line-width", "0")
	set("quote", "")
	set("compact-sequences", "false")
	set("follow-external-symlinks", "false")
	// --version is a local flag. A version test leaves it set, and a later
	// pack would print the version and exit 0.
	if flagErr := rootCmd.Flags().Set("version", "false"); flagErr != nil {
		t.Fatalf("set version: %v", flagErr)
	}
}

func restorePackFlags(t *testing.T) {
	t.Helper()
	origVerbose := verbose
	origIncludes := enableIncludes
	origAnchors := enableAnchors
	origBooleans := convertBooleans
	origCheck := check
	origCompact := compactSequences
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
		enableIncludes = origIncludes
		enableAnchors = origAnchors
		convertBooleans = origBooleans
		check = origCheck
		compactSequences = origCompact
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
			if flagErr := rootCmd.PersistentFlags().Set(name, value); flagErr != nil {
				t.Errorf("restore %s: %v", name, flagErr)
			}
		}
		onOff := func(v bool) string {
			if v {
				return "true"
			}
			return "false"
		}
		set("verbose", onOff(origVerbose))
		set("enable-includes", onOff(origIncludes))
		set("enable-anchors", onOff(origAnchors))
		set("convert-booleans", onOff(origBooleans))
		set("check", onOff(origCheck))
		set("compact-sequences", onOff(origCompact))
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
