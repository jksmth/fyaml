package cli

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jksmth/fyaml"
)

var (
	unpackSplits        []string
	unpackDryRun        bool
	unpackForce         bool
	unpackNoOrderPrefix bool
)

var unpackCmd = &cobra.Command{
	Use:   "unpack FILE DIR",
	Short: "Split a YAML file into an FYAML directory structure",
	Long: `Unpack splits a single YAML document into an FYAML directory tree that pack
renders back to the same document.

By default, each top-level map is split one level into subdirectories and files,
while scalars, lists, and anchored values stay in the parent @ file. Use --split
to target specific dotted paths (with optional '*' single-level wildcards and
quoted keys such as config["app.yaml"]).

Note: go-yaml and fyaml's preserve-mode dumper normalize blank lines, comment
spacing, leading '---', and indentation; !include directives are not reconstructed.

Examples:
  fyaml unpack ci.yml ./workflow
  fyaml unpack ci.yml ./workflow --split jobs
  fyaml unpack compose.yml ./compose --split 'services.*.environment'
  fyaml unpack values.yaml ./values --dry-run`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		parsedQuote, err := fyaml.ParseQuotePreference(quote)
		if err != nil {
			return err
		}
		if indent < 1 {
			return fmt.Errorf("invalid indent: %d (must be at least 1)", indent)
		}

		opts := fyaml.UnpackOptions{
			File:            args[0],
			Dir:             args[1],
			Split:           unpackSplits,
			DryRun:          unpackDryRun,
			Force:           unpackForce,
			NoOrderPrefix:   unpackNoOrderPrefix,
			Indent:          indent,
			QuotePreference: parsedQuote,
			Logger:          log,
		}
		if compactSequences {
			t := true
			opts.CompactSeqIndent = &t
		}

		res, err := fyaml.Unpack(context.Background(), opts)
		if err != nil {
			return fmt.Errorf("unpack error: %w", err)
		}

		out := cmd.OutOrStdout()
		if unpackDryRun {
			writeUnpackTree(out, res.Files)
		}
		_, _ = fmt.Fprintln(out, res.Summary)
		return nil
	},
}

func init() {
	unpackCmd.Flags().StringArrayVar(&unpackSplits, "split", nil,
		"Dotted path to split (repeatable; supports '*' single-level wildcard and quoted keys)")
	unpackCmd.Flags().BoolVar(&unpackDryRun, "dry-run", false,
		"Print the planned file tree and summary without writing files")
	unpackCmd.Flags().BoolVar(&unpackForce, "force", false,
		"Allow writing into a non-empty destination directory")
	unpackCmd.Flags().BoolVar(&unpackNoOrderPrefix, "no-order-prefix", false,
		"Omit numeric ordering prefixes when splitting lists (reserved for v2)")
}

type treeDir struct {
	dirs  map[string]*treeDir
	files []string
}

func writeUnpackTree(w io.Writer, relPaths []string) {
	root := &treeDir{dirs: make(map[string]*treeDir)}
	for _, p := range relPaths {
		parts := strings.Split(p, "/")
		cur := root
		for _, d := range parts[:len(parts)-1] {
			next, ok := cur.dirs[d]
			if !ok {
				next = &treeDir{dirs: make(map[string]*treeDir)}
				cur.dirs[d] = next
			}
			cur = next
		}
		cur.files = append(cur.files, parts[len(parts)-1])
	}
	printTreeDir(w, root, 0)
}

func printTreeDir(w io.Writer, d *treeDir, depth int) {
	type entry struct {
		name  string
		isDir bool
		sub   *treeDir
	}
	var entries []entry
	for _, f := range d.files {
		entries = append(entries, entry{name: f})
	}
	for name, sub := range d.dirs {
		entries = append(entries, entry{name: name, isDir: true, sub: sub})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].name < entries[j].name
	})

	pad := strings.Repeat("  ", depth)
	for _, e := range entries {
		if e.isDir {
			_, _ = fmt.Fprintf(w, "%s%s/\n", pad, e.name)
			printTreeDir(w, e.sub, depth+1)
		} else {
			_, _ = fmt.Fprintf(w, "%s%s\n", pad, e.name)
		}
	}
}
