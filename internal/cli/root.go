package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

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

	// Pack flags (registered on the root pack command and the pack subcommand)
	dir                    string
	output                 string
	check                  bool
	diff                   bool
	format                 string
	includes               bool
	enableIncludes         bool
	convertBooleans        bool
	yamlVersion            string
	enableAnchors          bool
	anchors                string
	followExternalSymlinks bool
	indent                 int
	lineWidth              int
	mode                   string
	mergeStrategy          string
	chroot                 string
	compactSequences       bool
	indentLists            bool
	normalizeValues        bool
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
  fyaml -o out.yml --check --diff   # Verify and print a unified diff on mismatch
  fyaml --check < expected.yml      # Verify output matches stdin
  fyaml --check --output - < expected.yml  # Same as above (explicit)
  fyaml config/                     # Pack specific directory
  fyaml --dir pack                  # Pack directory named "pack" (avoids subcommand conflict)`,
	Args: packArgs,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		// Initialize logger based on global verbose flag
		// Always writes to stderr to avoid interfering with stdout
		log = logger.New(os.Stderr, verbose)
		if err := applyBoolNegations(cmd); err != nil {
			return markUsage(cmd, err)
		}
		return nil
	},
	RunE: runPack,
}

func runPack(cmd *cobra.Command, args []string) error {
	// Check for --version flag first
	if showVersion, _ := cmd.Flags().GetBool("version"); showVersion {
		fmt.Println(version.Full())
		return nil
	}

	if err := checkPathFlags(cmd); err != nil {
		return markUsage(cmd, err)
	}

	// Validate flags early for better error messages
	parsedFormat, err := fyaml.ParseFormat(format)
	if err != nil {
		return markUsage(cmd, err)
	}

	parsedMode, err := fyaml.ParseMode(mode)
	if err != nil {
		return markUsage(cmd, err)
	}

	parsedMerge, err := fyaml.ParseMergeStrategy(mergeStrategy)
	if err != nil {
		return markUsage(cmd, err)
	}

	parsedQuote, err := fyaml.ParseQuote(quote)
	if err != nil {
		return markUsage(cmd, err)
	}

	if normalizeValues && parsedMode == fyaml.ModePreserve {
		return markUsage(cmd, usageErrorf("--normalize-values cannot be used with --mode preserve"))
	}

	if parsedFormat == fyaml.FormatJSON {
		if indent < 1 {
			return markUsage(cmd, usageErrorf("invalid indent: %d (must be at least 1)", indent))
		}
	} else if indent < 2 || indent > 9 {
		return markUsage(cmd, usageErrorf("invalid indent: %d (must be 2-9 for YAML)", indent))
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
		return markUsage(cmd, err)
	}

	parsedYAMLVersion, err := resolveYAMLVersion(cmd)
	if err != nil {
		return markUsage(cmd, err)
	}

	parsedAnchors, err := resolveAnchors(cmd)
	if err != nil {
		return markUsage(cmd, err)
	}

	// Build PackOptions from flags
	opts := fyaml.PackOptions{
		Dir:                    targetDir,
		Format:                 parsedFormat,
		Mode:                   parsedMode,
		Merge:                  parsedMerge,
		Includes:               parsedIncludes,
		YAMLVersion:            parsedYAMLVersion,
		NormalizeValues:        normalizeValues,
		Anchors:                parsedAnchors,
		FollowExternalSymlinks: followExternalSymlinks,
		Indent:                 indent,
		LineWidth:              lineWidth,
		Quote:                  parsedQuote,
		Chroot:                 chroot,
		Logger:                 log,
	}

	parsedIndentLists, err := resolveIndentLists(cmd)
	if err != nil {
		return markUsage(cmd, err)
	}
	opts.IndentLists = parsedIndentLists

	showDiff, err := resolveDiff(cmd)
	if err != nil {
		return markUsage(cmd, err)
	}

	if check {
		err := handleCheck(output, opts)
		// For check mismatches, suppress usage/help output and error message
		if errors.Is(err, fyaml.ErrCheckMismatch) {
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			// Print a clean message to stderr
			fmt.Fprintf(os.Stderr, "fyaml check: output is not up to date\n")
			if showDiff {
				var mm *fyaml.CheckMismatchError
				if errors.As(err, &mm) && mm.Diff != "" {
					fmt.Fprint(os.Stderr, mm.Diff)
				}
			}
			return err
		}
		return err
	}

	// Call the public API
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		return wrapPackError(err)
	}

	return writeOutput(output, result)
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() error {
	cmd, err := rootCmd.ExecuteC()
	if err != nil && isUsageError(err) && cmd.SilenceUsage {
		fmt.Fprint(os.Stderr, cmd.UsageString())
	}
	rootCmd.SilenceUsage = true
	packCmd.SilenceUsage = true
	unpackCmd.SilenceUsage = true
	versionCmd.SilenceUsage = true
	return err
}

func init() {
	rootCmd.SilenceUsage = true
	packCmd.SilenceUsage = true
	unpackCmd.SilenceUsage = true
	versionCmd.SilenceUsage = true

	flagError := func(cmd *cobra.Command, err error) error {
		return markUsage(cmd, err)
	}
	rootCmd.SetFlagErrorFunc(flagError)
	packCmd.SetFlagErrorFunc(flagError)
	unpackCmd.SetFlagErrorFunc(flagError)
	versionCmd.SetFlagErrorFunc(flagError)

	// Global flags (persistent = available to all subcommands)
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false,
		"Show debug output (applies to all commands)")
	registerBoolNegations(rootCmd.PersistentFlags())

	registerPackFlags(rootCmd)
	registerPackFlags(packCmd)
	registerUnpackFlags(unpackCmd)

	// Version flag
	rootCmd.Flags().BoolP("version", "V", false,
		"Print version information and exit")
	registerBoolNegations(rootCmd.Flags())

	setBoolNegationHelp(rootCmd)
	setBoolNegationHelp(packCmd)
	setBoolNegationHelp(unpackCmd)
	setBoolNegationHelp(versionCmd)

	rootCmd.AddCommand(packCmd)
	rootCmd.AddCommand(unpackCmd)
	rootCmd.AddCommand(versionCmd)
}

// resolveYAMLVersion maps --yaml-version and its --convert-booleans alias onto
// the library YAMLVersion option. The alias true means 1.1 and false means 1.2.
// Setting both flags to different values is an error.
func resolveYAMLVersion(cmd *cobra.Command) (fyaml.YAMLVersion, error) {
	flags := cmd.Flags()
	versionSet := flags.Changed("yaml-version")
	aliasSet := flags.Changed("convert-booleans") || flags.Changed("no-convert-booleans")

	parsed := fyaml.YAMLVersionAuto
	if versionSet {
		var err error
		parsed, err = fyaml.ParseYAMLVersion(yamlVersion)
		if err != nil {
			return "", err
		}
	}

	aliasVersion := fyaml.YAMLVersion12
	if convertBooleans {
		aliasVersion = fyaml.YAMLVersion11
	}
	if versionSet && aliasSet && parsed != aliasVersion {
		return "", usageErrorf("--yaml-version and --convert-booleans are set to different values")
	}
	if versionSet {
		return parsed, nil
	}
	if aliasSet {
		return aliasVersion, nil
	}
	return fyaml.YAMLVersionAuto, nil
}

// resolveIndentLists maps --indent-lists and its inverted --compact-sequences
// alias onto the library IndentLists option. --compact-sequences=false and
// --no-compact-sequences select IndentListsOn. Setting the alias and
// --indent-lists to values that disagree is an error.
func resolveIndentLists(cmd *cobra.Command) (fyaml.IndentLists, error) {
	flags := cmd.Flags()
	indentSet := flags.Changed("indent-lists") || flags.Changed("no-indent-lists")
	aliasSet := flags.Changed("compact-sequences") || flags.Changed("no-compact-sequences")
	on := indentLists
	aliasOn := !compactSequences
	if indentSet && aliasSet && on != aliasOn {
		return "", usageErrorf("--indent-lists and --compact-sequences are set to different values")
	}
	switch {
	case indentSet:
		if on {
			return fyaml.IndentListsOn, nil
		}
		return fyaml.IndentListsOff, nil
	case aliasSet:
		if aliasOn {
			return fyaml.IndentListsOn, nil
		}
		return fyaml.IndentListsOff, nil
	default:
		return "", nil
	}
}

// resolveAnchors maps --anchors, FYAML_ANCHORS, a config file key, and the
// --enable-anchors alias onto the library Anchors option. Precedence is
// flag, environment, config file, then the library default. --enable-anchors
// true is global and false is document. Setting the alias and --anchors to
// values that disagree is an error.
func resolveAnchors(cmd *cobra.Command) (fyaml.AnchorScope, error) {
	flags := cmd.Flags()
	flagSet := flags.Changed("anchors")
	aliasSet := flags.Changed("enable-anchors") || flags.Changed("no-enable-anchors")

	aliasScope := fyaml.AnchorsDocument
	if enableAnchors {
		aliasScope = fyaml.AnchorsGlobal
	}
	if flagSet && aliasSet {
		parsed, err := fyaml.ParseAnchorScope(anchors)
		if err != nil {
			return "", err
		}
		if parsed != aliasScope {
			return "", usageErrorf("--anchors and --enable-anchors are set to different values")
		}
		return parsed, nil
	}
	if flagSet {
		return fyaml.ParseAnchorScope(anchors)
	}
	if aliasSet {
		return aliasScope, nil
	}

	if env, ok := os.LookupEnv("FYAML_ANCHORS"); ok && env != "" {
		parsed, err := fyaml.ParseAnchorScope(env)
		if err != nil {
			return "", fmt.Errorf("FYAML_ANCHORS: %w", err)
		}
		return parsed, nil
	}

	cfg, err := configAnchors()
	if err != nil {
		return "", err
	}
	if cfg != "" {
		parsed, err := fyaml.ParseAnchorScope(cfg)
		if err != nil {
			return "", err
		}
		return parsed, nil
	}
	return "", nil
}

// resolveIncludes maps --includes and its --enable-includes alias onto the
// library Includes option. --includes=false, --no-includes, and the matching
// alias forms select IncludesOff. Alias conflicts are rejected earlier.
func resolveIncludes(cmd *cobra.Command) (fyaml.Includes, error) {
	flags := cmd.Flags()
	includesSet := flags.Changed("includes") || flags.Changed("no-includes")
	aliasSet := flags.Changed("enable-includes") || flags.Changed("no-enable-includes")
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

// resolveDiff maps --diff, FYAML_DIFF, and a config file key onto whether a
// --check mismatch prints a unified diff. Precedence is flag, environment,
// config file, then the default (false).
func resolveDiff(cmd *cobra.Command) (bool, error) {
	flags := cmd.Flags()
	if flags.Changed("diff") || flags.Changed("no-diff") {
		return diff, nil
	}

	if env, ok := os.LookupEnv("FYAML_DIFF"); ok && env != "" {
		parsed, err := strconv.ParseBool(env)
		if err != nil {
			return false, fmt.Errorf("FYAML_DIFF: invalid value %q (must be true or false)", env)
		}
		return parsed, nil
	}

	cfg, found, err := configDiff()
	if err != nil {
		return false, err
	}
	if found {
		return cfg, nil
	}
	return false, nil
}
