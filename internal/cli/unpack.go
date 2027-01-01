package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jksmth/fyaml/v2"
)

var (
	unpackSplit       []string
	unpackDryRun      bool
	unpackForce       bool
	unpackYAMLVersion string
)

var unpackCmd = &cobra.Command{
	Use:   "unpack FILE DIR",
	Short: "Split a YAML file into a folder tree that pack can render back",
	Long: `Unpack splits a YAML file into a folder tree that pack renders back.

FILE is a .yml or .yaml document. DIR is the destination directory.

With no --split, each top-level map is split one level. --split PATH is
repeatable. Paths are dotted; each segment is an exact key or *, which
matches exactly one level. Quote a key that contains dots: config["app.yaml"].

Unpack is best effort and always verified. Scalars, lists, anchored maps,
unsafe names, and keys with comments stay in the parent @ file. Before
writing, unpack packs the planned tree with the same options as
fyaml pack DIR -m preserve and compares it with fyaml's preserve-mode
rendering of the input. If they differ, unpack writes nothing.

--dry-run prints the planned tree and summary and writes nothing.
It runs the same destination checks as a write.
--force allows a destination that is not empty. Unpack writes only the
planned files, leaves every other existing file in place, and reports
each existing file it overwrites. Existing files and loadable file
symlinks that pack would load are included in the self-check. If they
change the packed result, unpack writes nothing and names those files.
--yaml-version selects auto, 1.1, or 1.2, the same values as pack.`,
	Args: unpackArgs,
	RunE: runUnpack,
}

func unpackArgs(cmd *cobra.Command, args []string) error {
	if len(args) != 2 {
		return markUsage(cmd, usageErrorf("unpack requires FILE and DIR"))
	}
	return nil
}

func runUnpack(cmd *cobra.Command, args []string) error {
	version, err := fyaml.ParseYAMLVersion(unpackYAMLVersion)
	if err != nil {
		return err
	}
	opts := fyaml.UnpackOptions{
		File:        args[0],
		Dir:         args[1],
		Split:       unpackSplit,
		DryRun:      unpackDryRun,
		Force:       unpackForce,
		YAMLVersion: version,
		Logger:      log,
	}
	result, err := fyaml.Unpack(context.Background(), opts)
	if err != nil {
		return err
	}
	if unpackDryRun {
		fmt.Print(result.Tree())
	}
	fmt.Print(result.Summary())
	return nil
}

func registerUnpackFlags(cmd *cobra.Command) {
	cmd.Flags().StringArrayVar(&unpackSplit, "split", nil,
		"Split this dotted path one level; repeatable. A segment is an exact key or *. Quote a key that contains dots: config[\"app.yaml\"]")
	cmd.Flags().BoolVar(&unpackDryRun, "dry-run", false,
		"Print the planned tree and summary without writing")
	cmd.Flags().BoolVar(&unpackForce, "force", false,
		"Write planned files into a destination that is not empty")
	cmd.Flags().StringVar(&unpackYAMLVersion, "yaml-version", "auto",
		"YAML version used to read the input: auto, 1.1, or 1.2")
	registerBoolNegations(cmd.Flags())
}
