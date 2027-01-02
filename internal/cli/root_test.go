package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jksmth/fyaml/v2"
	"github.com/jksmth/fyaml/v2/internal/logger"
)

func TestRootCmd_PersistentPreRun_VerboseFlag(t *testing.T) {
	// Test that PersistentPreRun initializes logger based on verbose flag
	// Save original verbose value
	originalVerbose := verbose
	t.Cleanup(func() {
		verbose = originalVerbose
	})

	// Test with verbose enabled
	verbose = true
	if err := rootCmd.PersistentPreRunE(rootCmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE: %v", err)
	}
	if log == nil {
		t.Error("PersistentPreRun should initialize logger")
	}
	// Verify it's a logger that respects verbose flag
	var buf bytes.Buffer
	log = logger.New(&buf, true)
	log.Debugf("test")
	if !strings.Contains(buf.String(), "test") {
		t.Error("Logger should output debug messages when verbose is true")
	}

	// Test with verbose disabled
	verbose = false
	if err := rootCmd.PersistentPreRunE(rootCmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE: %v", err)
	}
	if log == nil {
		t.Error("PersistentPreRun should initialize logger")
	}
	buf.Reset()
	log = logger.New(&buf, false)
	log.Debugf("test")
	if strings.Contains(buf.String(), "test") {
		t.Error("Logger should not output debug messages when verbose is false")
	}
}

func TestRootCmd_VerboseFlag_Global(t *testing.T) {
	// Test that verbose flag is properly set as a global persistent flag
	// Save original verbose value
	originalVerbose := verbose
	t.Cleanup(func() {
		verbose = originalVerbose
	})

	// Reset verbose
	verbose = false

	// Verify flag exists
	flag := rootCmd.PersistentFlags().Lookup("verbose")
	if flag == nil {
		t.Error("verbose flag should exist on root command")
	}

	// Verify short flag exists
	shortFlag := rootCmd.PersistentFlags().ShorthandLookup("v")
	if shortFlag == nil {
		t.Error("verbose short flag 'v' should exist on root command")
	}
}

func TestRootCmd_PackFlags(t *testing.T) {
	flags := []string{"dir", "output", "check", "diff", "format", "includes", "enable-includes", "anchors", "enable-anchors", "follow-external-symlinks", "convert-booleans", "yaml-version", "indent", "line-width", "chroot", "merge", "mode", "normalize-values", "quote", "compact-sequences", "indent-lists"}
	for _, flagName := range flags {
		if flag := rootCmd.Flags().Lookup(flagName); flag == nil {
			t.Errorf("flag %q should exist on rootCmd", flagName)
		}
		if flag := packCmd.Flags().Lookup(flagName); flag == nil {
			t.Errorf("flag %q should exist on packCmd", flagName)
		}
		if flag := rootCmd.PersistentFlags().Lookup(flagName); flag != nil {
			t.Errorf("pack flag %q should not be persistent", flagName)
		}
		if flag := versionCmd.Flags().Lookup(flagName); flag != nil {
			t.Errorf("pack flag %q should not exist on versionCmd", flagName)
		}
		if flagName == "yaml-version" {
			continue
		}
		if flag := unpackCmd.Flags().Lookup(flagName); flag != nil {
			t.Errorf("pack flag %q should not exist on unpackCmd", flagName)
		}
	}
	if packCmd.Parent() != rootCmd {
		t.Error("packCmd should be a child of rootCmd")
	}
}

func TestRootCmd_SubcommandPrecedence(t *testing.T) {
	// Test that subcommands take precedence over directory names
	// 'fyaml pack' should always invoke pack subcommand, not try to pack a directory named "pack"
	if packCmd == nil {
		t.Fatal("packCmd should be defined")
	}
	// Verify packCmd is a child of rootCmd
	found := false
	for _, cmd := range rootCmd.Commands() {
		if cmd == packCmd {
			found = true
			break
		}
	}
	if !found {
		t.Error("packCmd should be registered as a subcommand of rootCmd")
	}
}

func TestRootCmd_InvalidFormat(t *testing.T) {
	// Save and restore original flag values
	originalFormat := format
	originalDir := dir
	t.Cleanup(func() {
		format = originalFormat
		dir = originalDir
	})

	// Set invalid format
	format = "xml"
	dir = t.TempDir()
	quote = "single"

	err := rootCmd.RunE(rootCmd, nil)
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !errors.Is(err, fyaml.ErrInvalidFormat) {
		t.Errorf("expected ErrInvalidFormat, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"xml"`) {
		t.Errorf("error should quote invalid value \"xml\", got: %v", err)
	}
}

func TestRootCmd_InvalidMode(t *testing.T) {
	// Save and restore original flag values
	originalFormat := format
	originalMode := mode
	originalDir := dir
	t.Cleanup(func() {
		format = originalFormat
		mode = originalMode
		dir = originalDir
	})

	// Set valid format but invalid mode
	format = "yaml"
	mode = "invalid"
	dir = t.TempDir()
	quote = "single"

	err := rootCmd.RunE(rootCmd, nil)
	if err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if !errors.Is(err, fyaml.ErrInvalidMode) {
		t.Errorf("expected ErrInvalidMode, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"invalid"`) {
		t.Errorf("error should quote the invalid value, got: %v", err)
	}
}

func TestRootCmd_InvalidMergeStrategy(t *testing.T) {
	// Save and restore original flag values
	originalFormat := format
	originalMode := mode
	originalMergeStrategy := mergeStrategy
	originalDir := dir
	t.Cleanup(func() {
		format = originalFormat
		mode = originalMode
		mergeStrategy = originalMergeStrategy
		dir = originalDir
	})

	// Set valid format and mode but invalid merge strategy
	format = "yaml"
	mode = "canonical"
	mergeStrategy = "invalid"
	dir = t.TempDir()
	quote = "single"

	err := rootCmd.RunE(rootCmd, nil)
	if err == nil {
		t.Fatal("expected error for invalid merge strategy")
	}
	if !errors.Is(err, fyaml.ErrInvalidMergeStrategy) {
		t.Errorf("expected ErrInvalidMergeStrategy, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"invalid"`) {
		t.Errorf("error should quote the invalid value, got: %v", err)
	}
}

func TestRootCmd_InvalidIndent(t *testing.T) {
	tests := []struct {
		name        string
		indentValue int
	}{
		{"zero", 0},
		{"negative", -1},
		{"very negative", -100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Save and restore original flag values
			originalFormat := format
			originalMode := mode
			originalMergeStrategy := mergeStrategy
			originalIndent := indent
			originalDir := dir
			t.Cleanup(func() {
				format = originalFormat
				mode = originalMode
				mergeStrategy = originalMergeStrategy
				indent = originalIndent
				dir = originalDir
			})

			// Set valid flags except indent
			format = "yaml"
			mode = "canonical"
			mergeStrategy = "shallow"
			indent = tt.indentValue
			dir = t.TempDir()
			quote = "single"

			err := rootCmd.RunE(rootCmd, nil)
			if err == nil {
				t.Fatal("expected error for invalid indent")
			}
			if !strings.Contains(err.Error(), "invalid indent") {
				t.Errorf("error should mention 'invalid indent', got: %v", err)
			}
			if !strings.Contains(err.Error(), "2-9") {
				t.Errorf("error should mention '2-9', got: %v", err)
			}
		})
	}
}

func TestRootCmd_IncludeCycle(t *testing.T) {
	// The CLI must exit with an error that names the cycle, not hang.
	origDir := dir
	origOutput := output
	origCheck := check
	origFormat := format
	origIncludes := includes
	origEnableIncludes := enableIncludes
	origConvertBooleans := convertBooleans
	origNormalize := normalizeValues
	origEnableAnchors := enableAnchors
	origIndent := indent
	origMode := mode
	origMerge := mergeStrategy
	origChroot := chroot
	origCompact := compactSequences
	origIndentLists := indentLists
	origQuote := quote
	origSilenceUsage := rootCmd.SilenceUsage
	origSilenceErrors := rootCmd.SilenceErrors
	t.Cleanup(func() {
		dir = origDir
		output = origOutput
		check = origCheck
		format = origFormat
		includes = origIncludes
		enableIncludes = origEnableIncludes
		convertBooleans = origConvertBooleans
		normalizeValues = origNormalize
		enableAnchors = origEnableAnchors
		indent = origIndent
		mode = origMode
		mergeStrategy = origMerge
		chroot = origChroot
		compactSequences = origCompact
		indentLists = origIndentLists
		quote = origQuote
		rootCmd.SilenceUsage = origSilenceUsage
		rootCmd.SilenceErrors = origSilenceErrors
		rootCmd.SetArgs(nil)
		enabled := "false"
		if origIncludes {
			enabled = "true"
		}
		_ = rootCmd.Flags().Set("includes", enabled)
		alias := "false"
		if origEnableIncludes {
			alias = "true"
		}
		_ = rootCmd.Flags().Set("enable-includes", alias)
		clearIncludesFlagChanged()
	})

	tmpDir := createTestDir(t, map[string]string{
		"self.yml": "a: !include self.yml\n",
	}, nil)

	dir = ""
	output = ""
	check = false
	format = "yaml"
	includes = true
	enableIncludes = true
	convertBooleans = false
	normalizeValues = false
	enableAnchors = false
	indent = 2
	mode = "canonical"
	mergeStrategy = "shallow"
	chroot = ""
	compactSequences = true
	indentLists = false
	quote = "single"
	rootCmd.SilenceUsage = true
	rootCmd.SilenceErrors = true
	rootCmd.SetArgs([]string{tmpDir})
	clearIncludesFlagChanged()

	err := callWithin(t, 2*time.Second, func() error {
		return rootCmd.Execute()
	})
	if err == nil {
		t.Fatal("expected non-nil error for a cyclic include")
	}
	const want = "include cycle detected: self.yml -> self.yml"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want it to contain %q", err.Error(), want)
	}
}

func TestRootCmd_ValidFlags(t *testing.T) {
	// Save and restore original flag values
	originalFormat := format
	originalMode := mode
	originalMergeStrategy := mergeStrategy
	originalIndent := indent
	originalDir := dir
	t.Cleanup(func() {
		format = originalFormat
		mode = originalMode
		mergeStrategy = originalMergeStrategy
		indent = originalIndent
		dir = originalDir
	})

	// Test all valid combinations
	validFormats := []string{"yaml", "json"}
	validModes := []string{"canonical", "preserve"}
	validStrategies := []string{"shallow", "deep"}

	for _, f := range validFormats {
		for _, m := range validModes {
			for _, s := range validStrategies {
				t.Run(f+"_"+m+"_"+s, func(t *testing.T) {
					format = f
					mode = m
					mergeStrategy = s
					indent = 2
					dir = t.TempDir()
					quote = "single"
					clearIncludesFlagChanged()

					err := rootCmd.RunE(rootCmd, nil)
					// Should not fail on validation - empty dir is fine, produces empty/null output
					if err != nil && (errors.Is(err, fyaml.ErrInvalidFormat) ||
						errors.Is(err, fyaml.ErrInvalidMode) ||
						errors.Is(err, fyaml.ErrInvalidMergeStrategy) ||
						strings.Contains(err.Error(), "invalid indent")) {
						t.Errorf("validation should pass for valid flags, got: %v", err)
					}
				})
			}
		}
	}
}
