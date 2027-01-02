package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const boolNegationHelp = "Any boolean flag can be negated with --no-."

// usageError marks a bad flag or argument. Usage is printed for these errors only.
type usageError struct {
	err error
}

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func usageErrorf(format string, args ...any) error {
	return usageError{err: fmt.Errorf(format, args...)}
}

func wrapUsage(err error) error {
	if err == nil {
		return nil
	}
	return usageError{err: err}
}

func markUsage(cmd *cobra.Command, err error) error {
	if err == nil {
		return nil
	}
	cmd.SilenceUsage = false
	return wrapUsage(err)
}

func isUsageError(err error) bool {
	if err == nil {
		return false
	}
	var u usageError
	if errors.As(err, &u) {
		return true
	}
	msg := err.Error()
	for _, needle := range []string{
		"unknown command",
		"unknown flag",
		"unknown shorthand flag",
		"flag needs an argument",
		"bad flag syntax",
		"required flag",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// flagAliases maps a CLI-only alias to the flag it replaces.
var flagAliases = map[string]string{
	"enable-includes": "includes",
}

// registerPackFlags registers the flags used by pack on cmd. They are local to
// that command so other commands, such as version, reject them.
func registerPackFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&dir, "dir", "",
		"Explicitly specify directory to pack (avoids subcommand conflicts)")
	cmd.Flags().StringVarP(&output, "output", "o", "",
		"Write output to file, or '-' for stdout (with --check, '-' reads stdin)")
	cmd.Flags().BoolVarP(&check, "check", "c", false,
		"Compare generated output to --output file or stdin (if --output omitted or set to '-'), exit non-zero if different")
	cmd.Flags().BoolVar(&diff, "diff", false,
		"Print a unified diff on --check mismatch")
	cmd.Flags().StringVarP(&format, "format", "f", "yaml",
		"Output format: yaml or json")
	cmd.Flags().BoolVar(&includes, "includes", true,
		"Process !include, !include-text, and <<include(file)>>")
	cmd.Flags().BoolVar(&enableIncludes, "enable-includes", true,
		"Alias for --includes")
	cmd.Flags().StringVar(&yamlVersion, "yaml-version", "auto",
		"YAML version used to read files: auto, 1.1, or 1.2")
	cmd.Flags().BoolVar(&convertBooleans, "convert-booleans", false,
		"Alias for --yaml-version 1.1; false is --yaml-version 1.2")
	cmd.Flags().StringVar(&anchors, "anchors", "global",
		"How far anchors are shared: document, file, folder or global (default)")
	cmd.Flags().BoolVar(&enableAnchors, "enable-anchors", false,
		"Alias for --anchors global; false is --anchors document")
	cmd.Flags().BoolVar(&followExternalSymlinks, "follow-external-symlinks", false,
		"Pack file symlinks that resolve outside the pack directory (tree files only; does not affect !include)")
	cmd.Flags().IntVar(&indent, "indent", 2,
		"Number of spaces for indentation (YAML 2-9, JSON 1+)")
	cmd.Flags().IntVar(&lineWidth, "line-width", 0,
		"Wrap long plain YAML scalars at N columns. 0 or a negative value disables wrapping")
	cmd.Flags().StringVarP(&mode, "mode", "m", "canonical",
		"Output mode: canonical (sorted keys, no comments) or preserve (authored order and comments)")
	cmd.Flags().BoolVar(&normalizeValues, "normalize-values", false,
		"Write canonical YAML values in a standard form (0755 as 493, 1.10 as 1.1) instead of as written")
	cmd.Flags().StringVar(&mergeStrategy, "merge", "shallow",
		"Merge strategy: shallow (last wins) or deep (recursive)")
	cmd.Flags().StringVar(&chroot, "chroot", "",
		"Chroot root for includes; a leading / in an include path resolves from this directory (default: same as DIR)")
	cmd.Flags().BoolVar(&indentLists, "indent-lists", false,
		"Indent block sequences under their key")
	cmd.Flags().BoolVar(&compactSequences, "compact-sequences", true,
		"Alias for --indent-lists; false indents block sequences")
	cmd.Flags().StringVar(&quote, "quote", "single",
		"Style of quotes added to strings: single, double, or legacy")
	registerBoolNegations(cmd.Flags())
}

// registerBoolNegations adds a hidden --no-<name> flag for every boolean flag
// on fs that does not already have one.
func registerBoolNegations(fs *pflag.FlagSet) {
	var names []string
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Value.Type() != "bool" {
			return
		}
		if strings.HasPrefix(f.Name, "no-") {
			return
		}
		names = append(names, f.Name)
	})
	for _, name := range names {
		noName := "no-" + name
		if fs.Lookup(noName) != nil {
			continue
		}
		fs.Bool(noName, false, "")
		_ = fs.MarkHidden(noName)
	}
}

// applyBoolNegations applies --no-<name> flags, rejects --x with --no-x, and
// rejects an alias that disagrees with the flag it replaces.
func applyBoolNegations(cmd *cobra.Command) error {
	fs := cmd.Flags()
	var names []string
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Value.Type() != "bool" || strings.HasPrefix(f.Name, "no-") {
			return
		}
		names = append(names, f.Name)
	})
	for _, name := range names {
		noName := "no-" + name
		if fs.Lookup(noName) == nil {
			continue
		}
		pos := fs.Changed(name)
		neg := fs.Changed(noName)
		if pos && neg {
			return usageErrorf("--%s and --%s cannot be used together", name, noName)
		}
		if !neg {
			continue
		}
		noVal, err := fs.GetBool(noName)
		if err != nil {
			return err
		}
		if noVal {
			if err := fs.Set(name, "false"); err != nil {
				return err
			}
		}
	}

	for alias, canon := range flagAliases {
		if fs.Lookup(alias) == nil || fs.Lookup(canon) == nil {
			continue
		}
		aliasSet := fs.Changed(alias) || fs.Changed("no-"+alias)
		canonSet := fs.Changed(canon) || fs.Changed("no-"+canon)
		if !aliasSet || !canonSet {
			continue
		}
		aliasVal, err := fs.GetBool(alias)
		if err != nil {
			return err
		}
		canonVal, err := fs.GetBool(canon)
		if err != nil {
			return err
		}
		if aliasVal != canonVal {
			return usageErrorf("--%s and --%s are set to different values", canon, alias)
		}
	}
	return nil
}

func packArgs(cmd *cobra.Command, args []string) error {
	if err := checkBareBoolArg(cmd, args); err != nil {
		return markUsage(cmd, err)
	}
	if len(args) > 1 {
		return markUsage(cmd, usageErrorf("accepts at most 1 arg(s), received %d", len(args)))
	}
	if cmd.Flags().Changed("dir") && len(args) > 0 {
		return markUsage(cmd, usageErrorf("unexpected argument %q: directory already set by --dir", args[0]))
	}
	return nil
}

func checkBareBoolArg(cmd *cobra.Command, args []string) error {
	for _, val := range args {
		if val != "true" && val != "false" {
			continue
		}
		if name := lastChangedBoolFlag(cmd); name != "" {
			return usageErrorf("unexpected argument %q where a directory is expected; did you mean --%s=%s or --no-%s?", val, name, val, name)
		}
		return usageErrorf("unexpected argument %q where a directory is expected", val)
	}
	return nil
}

func lastChangedBoolFlag(cmd *cobra.Command) string {
	var name string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if !f.Changed || f.Value.Type() != "bool" {
			return
		}
		if strings.HasPrefix(f.Name, "no-") {
			name = strings.TrimPrefix(f.Name, "no-")
			return
		}
		name = f.Name
	})
	if alias, ok := flagAliases[name]; ok {
		return alias
	}
	return name
}

func checkPathFlags(cmd *cobra.Command) error {
	for _, name := range []string{"dir", "output", "chroot"} {
		if !cmd.Flags().Changed(name) {
			continue
		}
		val, err := cmd.Flags().GetString(name)
		if err != nil {
			return err
		}
		if val == "true" || val == "false" {
			return usageErrorf("invalid --%s value %q: expected a path", name, val)
		}
	}
	return nil
}

func setBoolNegationHelp(cmd *cobra.Command) {
	cmd.SetUsageTemplate(cmd.UsageTemplate() + "\n" + boolNegationHelp + "\n")
}
