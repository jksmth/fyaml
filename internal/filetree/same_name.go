package filetree

import "strings"

// warnSameNameFiles logs one warning for each group of files in n that differ only
// by extension. Those files map to the same key, or merge into the same parent
// map, and later files win. Merge behavior is unchanged.
func warnSameNameFiles(n *Node, opts *Options) {
	if n == nil {
		return
	}
	order := []string{}
	groups := map[string][]*Node{}
	for _, child := range n.Children {
		if child.Info.IsDir() || !isYaml(child.Info) {
			continue
		}
		key := child.name()
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], child)
	}
	for _, key := range order {
		files := groups[key]
		if len(files) < 2 {
			continue
		}
		paths := make([]string, len(files))
		for i, file := range files {
			paths[i] = file.packRelPath(opts)
		}
		list := joinAnd(paths)
		quant := "all"
		if len(files) == 2 {
			quant = "both"
		}
		if files[0].rootFile() || files[0].specialCase() {
			opts.log().Warnf("%s %s merge into the parent map; they are merged in that order, later files win", list, quant)
			continue
		}
		opts.log().Warnf("%s %s set key %q; they are merged in that order, later files win", list, quant, key)
	}
}

// joinAnd lists names as "a and b" or "a, b and c".
func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}
