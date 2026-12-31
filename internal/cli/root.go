package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/jksmth/fyaml/v2"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/version"
)

var (
	// Global flags
	verbose bool

	// Global logger, initialized in PersistentPreRun
	log logger.Logger

	// Pack flags (shared between root and pack subcommand)
	dir                    string
	output                 string
	check                  bool
	format                 string
	includes               bool
	enableIncludes         bool
	convertBooleans        bool
	enableAnchors          bool
	followExternalSymlinks bool
	indent                 int
	lineWidth              int
	mode                   string
	mergeStrategy          string
	chroot                 string
	compactSequences       bool
	quote                  string
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "fyaml [DIR]",
	Short: "Compile directory-structured YAML/JSON into a single document",
	Long: `fyaml compiles a directory of YAML/JSON files into a single document.

Organize your YAML/JSON configuration across multiple files and directories, then
use fyaml to combine them into one file. Directory names become map keys,
file names (without extension) become nested keys, and files starting with
@ merge their contents into the parent directory.

Examples:
  fyaml                             # Pack current directory to stdout (YAML)
  fyaml -o out.yml                  # Pack current directory to file
  fyaml --format json               # Output as JSON
  fyaml -o out.yml --check          # Verify output matches file
  fyaml --check < expected.yml      # Verify output matches stdin
  fyaml --check --output - < expected.yml  # Same as above (explicit)
  fyaml config/                     # Pack specific directory
  fyaml --dir pack                  # Pack directory named "pack" (avoids subcommand conflict)`,
	Args: cobra.MaximumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// Initialize logger based on global verbose flag
		// Always writes to stderr to avoid interfering with stdout
		log = logger.New(os.Stderr, verbose)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		// Check for --version flag first
		if showVersion, _ := cmd.Flags().GetBool("version"); showVersion {
			fmt.Println(version.Full())
			return nil
		}

		// Validate flags early for better error messages
		parsedFormat, err := fyaml.ParseFormat(format)
		if err != nil {
			return err
		}

		parsedMode, err := fyaml.ParseMode(mode)
		if err != nil {
			return err
		}

		parsedMergeStrategy, err := fyaml.ParseMergeStrategy(mergeStrategy)
		if err != nil {
			return err
		}

		parsedQuote, err := fyaml.ParseQuotePreference(quote)
		if err != nil {
			return err
		}

		if indent < 1 {
			return fmt.Errorf("invalid indent: %d (must be at least 1)", indent)
		}

		// Determine directory: --dir flag takes precedence, then positional arg, then default
		targetDir := dir
		if targetDir == "" {
			if len(args) > 0 {
				targetDir = args[0]
			} else {
				targetDir = "."
			}
		}

		parsedIncludes, err := resolveIncludes(cmd)
		if err != nil {
			return err
		}

		// Build PackOptions from flags
		opts := fyaml.PackOptions{
			Dir:                    targetDir,
			Format:                 parsedFormat,
			Mode:                   parsedMode,
			MergeStrategy:          parsedMergeStrategy,
			Includes:               parsedIncludes,
			ConvertBooleans:        convertBooleans,
			EnableAnchors:          enableAnchors,
			FollowExternalSymlinks: followExternalSymlinks,
			Indent:                 indent,
			LineWidth:              lineWidth,
			QuotePreference:        parsedQuote,
			Chroot:                 chroot,
			Logger:                 log,
		}
		// Set compact sequences if flag is set (v4 style is opt-in)
		if compactSequences {
			t := true
			opts.CompactSeqIndent = &t
		}

		// Call the public API
		result, err := fyaml.Pack(context.Background(), opts)
		if err != nil {
			return fmt.Errorf("pack error: %w", err)
		}

		if check {
			err := handleCheck(output, result, format)
			// For check mismatches, suppress usage/help output and error message
			if errors.Is(err, fyaml.ErrCheckMismatch) {
				cmd.SilenceUsage = true
				cmd.SilenceErrors = true
				// Print a clean message to stderr
				fmt.Fprintf(os.Stderr, "fyaml check: output is not up to date\n")
				return err
			}
			return err
		}

		return writeOutput(output, result)
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	// Global flags (persistent = available to all subcommands)
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false,
		"Show debug output (applies to all commands)")

	// Pack flags (persistent = available to root and pack subcommand)
	rootCmd.PersistentFlags().StringVar(&dir, "dir", "",
		"Explicitly specify directory to pack (avoids subcommand conflicts)")
	rootCmd.PersistentFlags().StringVarP(&output, "output", "o", "",
		"Write output to file, or '-' for stdin when used with --check (default: stdout)")
	rootCmd.PersistentFlags().BoolVarP(&check, "check", "c", false,
		"Compare generated output to --output file or stdin (if --output omitted or set to '-'), exit non-zero if different")
	rootCmd.PersistentFlags().StringVarP(&format, "format", "f", "yaml",
		"Output format: yaml or json (default: yaml)")
	rootCmd.PersistentFlags().BoolVar(&includes, "includes", true,
		"Process !include, !include-text, and <<include(file)>> (--includes=false leaves them unresolved)")
	rootCmd.PersistentFlags().BoolVar(&enableIncludes, "enable-includes", true,
		"Alias for --includes")
	rootCmd.PersistentFlags().BoolVar(&convertBooleans, "convert-booleans", false,
		"Convert unquoted YAML 1.1 boolean values (on/off, yes/no) to true/false")
	rootCmd.PersistentFlags().BoolVar(&enableAnchors, "enable-anchors", false,
		"Enable anchor references across different files")
	rootCmd.PersistentFlags().BoolVar(&followExternalSymlinks, "follow-external-symlinks", false,
		"Pack file symlinks that resolve outside the pack directory (tree files only; does not affect !include)")
	rootCmd.PersistentFlags().IntVar(&indent, "indent", 2,
		"Number of spaces for indentation (YAML 2-9, JSON 1+)")
	rootCmd.PersistentFlags().IntVar(&lineWidth, "line-width", 0,
		"Wrap long plain YAML scalars at N columns. 0 (default) or a negative value disables wrapping")
	rootCmd.PersistentFlags().StringVarP(&mode, "mode", "m", "canonical",
		"Output mode: 'canonical' (sorted keys, no comments) or 'preserve' (authored order and comments)")
	rootCmd.PersistentFlags().StringVar(&mergeStrategy, "merge", "shallow",
		"Merge strategy: 'shallow' (last wins) or 'deep' (recursive)")
	rootCmd.PersistentFlags().StringVar(&chroot, "chroot", "",
		"Security/confinement boundary for includes (default: same as DIR)")
	rootCmd.PersistentFlags().BoolVar(&compactSequences, "compact-sequences", false,
		"Use compact sequence style (- ) instead of full block (  - ). Default: false (full block, v3 compatible)")
	rootCmd.PersistentFlags().StringVar(&quote, "quote", "",
		"String quoting style: single ('x'), double (\"x\"), or legacy (mixed, v3 compatible). Default: legacy")

	// Version flag
	rootCmd.Flags().BoolP("version", "V", false,
		"Print version information and exit")

	rootCmd.AddCommand(packCmd)
	rootCmd.AddCommand(versionCmd)
}

// resolveIncludes maps --includes and its --enable-includes alias onto the
// library Includes option. --includes=false and --enable-includes=false both
// select IncludesOff. Setting the two flags to different values is an error.
func resolveIncludes(cmd *cobra.Command) (fyaml.Includes, error) {
	flags := cmd.PersistentFlags()
	if flags.Lookup("includes") == nil {
		flags = cmd.Flags()
	}
	includesSet := flags.Changed("includes")
	aliasSet := flags.Changed("enable-includes")
	if includesSet && aliasSet && includes != enableIncludes {
		return "", fmt.Errorf("--includes and --enable-includes are set to different values")
	}
	on := true
	switch {
	case includesSet:
		on = includes
	case aliasSet:
		on = enableIncludes
	}
	if on {
		return fyaml.IncludesOn, nil
	}
	return fyaml.IncludesOff, nil
}
