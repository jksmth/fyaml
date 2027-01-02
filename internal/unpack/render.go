package unpack

import (
	"fmt"
	"sort"
	"strings"
)

func renderPlan(plan *unpackPlan) (map[string][]byte, error) {
	out := make(map[string][]byte, len(plan.files))
	for _, f := range plan.files {
		body, err := dumpPreserve(f.Node)
		if err != nil {
			return nil, err
		}
		out[f.Rel] = body
	}
	return out, nil
}

// PackRequest is what the self-check asks Pack to pack.
type PackRequest struct {
	Dir         string
	Mode        string
	IncludesOff bool
	YAMLVersion string
}

// packBackOptions are the options that pack the planned tree back.
func packBackOptions(plan *unpackPlan, opts Options) PackRequest {
	return PackRequest{Dir: opts.Dir, Mode: "preserve", IncludesOff: plan.hasInclude, YAMLVersion: opts.YAMLVersion}
}

func buildResult(plan *unpackPlan, rendered map[string][]byte, opts Options) *Result {
	flags := []string{"-m", "preserve"}
	packBack := packBackOptions(plan, opts)
	if packBack.IncludesOff {
		flags = append(flags, "--includes=false")
	}
	if opts.YAMLVersion != "auto" {
		flags = append(flags, "--yaml-version", opts.YAMLVersion)
	}
	result := &Result{
		Files:     sortedKeys(rendered),
		Splits:    plan.splits,
		Kept:      plan.kept,
		Reordered: plan.reordered,
		EmptyRoot: plan.emptyRoot,
		PackBack: PackBack{
			Dir:         opts.Dir,
			IncludesOff: packBack.IncludesOff,
			YAMLVersion: opts.YAMLVersion,
			Flags:       flags,
		},
	}
	return result
}

func splitSummaryNames(files []string) []string {
	out := make([]string, len(files))
	for i, file := range files {
		folder := strings.HasSuffix(file, "/")
		base := strings.TrimSuffix(file, "/")
		if j := strings.LastIndex(base, "/"); j >= 0 {
			base = base[j+1:]
		}
		if folder {
			base += "/"
		}
		out[i] = base
	}
	return out
}

func formatSummary(result *Result) string {
	var b strings.Builder
	for _, s := range result.Splits {
		fmt.Fprintf(&b, "split %s into %s\n", mapLabel(s.Path), strings.Join(splitSummaryNames(s.Files), ", "))
	}
	for _, k := range result.Kept {
		if surprisingKeep(k.Reason) {
			fmt.Fprintf(&b, "kept %s: %s\n", k.Path, k.Message)
		}
	}
	if result.EmptyRoot {
		fmt.Fprintf(&b, "empty map: wrote %s\n", emptyRootFile(result))
	}
	for _, path := range result.Reordered {
		fmt.Fprintf(&b, "%s: keys will be packed in file name order\n", mapLabel(path))
	}
	fmt.Fprintf(&b, "pack back with: fyaml pack %s %s\n", shellQuote(result.PackBack.Dir), strings.Join(result.PackBack.Flags, " "))
	return b.String()
}

// surprisingKeep reports whether Summary prints this kept entry. Expected keeps such
// as a scalar or an unselected key stay in Result.Kept and in debug logs.
func surprisingKeep(reason Reason) bool {
	switch reason {
	case ReasonNotSelected, ReasonScalar, ReasonList, ReasonAlias,
		ReasonNoMapChildren, ReasonNotExtracted:
		return false
	default:
		return true
	}
}

// mapLabel names a map in the summary. The top-level map has an empty path.
func mapLabel(path string) string {
	if path == "" {
		return "top level"
	}
	return path
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " \t\n\"'\\$`&;|<>()*?[]#~!{}") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func emptyRootFile(result *Result) string {
	for _, rel := range result.Files {
		if !strings.Contains(rel, "/") && strings.HasPrefix(rel, "@") {
			return rel
		}
	}
	// Empty-root unpack writes @.yml or @.yaml. The fallback stays for a
	// Result whose Files list does not name that parent file.
	return "@.yml"
}

func formatTree(dir string, files []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s/\n", dir)
	root := &treeNode{children: map[string]*treeNode{}}
	for _, rel := range files {
		parts := strings.Split(rel, "/")
		cur := root
		for i, p := range parts {
			if cur.children[p] == nil {
				cur.children[p] = &treeNode{name: p, children: map[string]*treeNode{}}
			}
			cur = cur.children[p]
			if i == len(parts)-1 {
				cur.file = true
			}
		}
	}
	writeTree(&b, root, "")
	return b.String()
}

type treeNode struct {
	name     string
	children map[string]*treeNode
	file     bool
}

func writeTree(b *strings.Builder, n *treeNode, prefix string) {
	names := make([]string, 0, len(n.children))
	for name := range n.children {
		names = append(names, name)
	}
	sort.Strings(names)
	for i, name := range names {
		child := n.children[name]
		last := i == len(names)-1
		branch := "├── "
		next := prefix + "│   "
		if last {
			branch = "└── "
			next = prefix + "    "
		}
		label := name
		if !child.file {
			label += "/"
		}
		fmt.Fprintf(b, "%s%s%s\n", prefix, branch, label)
		if !child.file {
			writeTree(b, child, next)
		}
	}
}
