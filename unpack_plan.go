package fyaml

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// plannedFile is one file the planner intends to write.
// OrderPrefix is unused for map splits. List splits will set it so an
// @-prefixed file can keep source order, for example alerts/@010-api.yml.
type plannedFile struct {
	Rel         string
	Node        *yaml.Node
	OrderPrefix int
}

type unpackPlan struct {
	files         []plannedFile
	kept          []UnpackKept
	splits        []UnpackSplit
	reordered     []string
	rootReordered bool
	emptyRoot     bool
	splitPaths    map[string]bool
	hasInclude    bool
	ext           string
}

type planState struct {
	ext     string
	specs   [][]splitSeg
	matched []bool
	plan    *unpackPlan
}

func planUnpack(root *yaml.Node, ext string, specs [][]splitSeg, originals []string) (*unpackPlan, error) {
	st := &planState{
		ext:     ext,
		specs:   specs,
		matched: make([]bool, len(specs)),
		plan: &unpackPlan{
			hasInclude: nodeHasInclude(root),
			ext:        ext,
			splitPaths: map[string]bool{},
		},
	}
	if root.Kind == yaml.MappingNode && len(root.Content) == 0 && defaultSplit(originals) {
		st.plan.files = []plannedFile{{Rel: "@" + ext, Node: root}}
		st.plan.emptyRoot = true
		return st.plan, nil
	}
	files, extracted, wrote, stayed, err := st.planMap(root, nil, "", true, false)
	if err != nil {
		return nil, err
	}
	if err := unmatchedSplit(st.matched, originals); err != nil {
		return nil, err
	}
	if !wrote {
		st.plan.files = []plannedFile{{Rel: "@" + ext, Node: root}}
		return st.plan, nil
	}
	files, stayed = keepRootTag(root, files, stayed, extracted, st)
	st.plan.files = append(st.plan.files, files...)
	if stayed != nil && (len(stayed.Content) > 0 || stayed.HeadComment != "" || rootTagNeedsParent(root, stayed)) {
		st.plan.files = append(st.plan.files, plannedFile{Rel: "@" + ext, Node: stayed})
	}
	st.plan.rootReordered = levelReordered(root, stayed, extracted, ext)
	st.plan.splitPaths[""] = true
	dedupeReorders(st.plan)
	return st.plan, nil
}

func defaultSplit(originals []string) bool {
	return len(originals) == 1 && originals[0] == "*"
}

func rootTagNeedsParent(root, stayed *yaml.Node) bool {
	return root != nil && root.Tag != "" && root.Tag != "!!map" && stayed != nil
}

func keepRootTag(root *yaml.Node, files []plannedFile, stayed *yaml.Node, extracted []string, st *planState) ([]plannedFile, *yaml.Node) {
	if !rootTagNeedsParent(root, stayed) || len(stayed.Content) > 0 || stayed.HeadComment != "" {
		return files, stayed
	}
	// An explicit root tag cannot live on a folder. Keep it on an @ file.
	// If the parent would be empty, pack drops it, so keep one extracted key.
	if len(extracted) == 0 {
		return files, stayed
	}
	last := strings.TrimSuffix(extracted[len(extracted)-1], "/")
	var keptFiles []plannedFile
	for _, f := range files {
		base := f.Rel
		if i := strings.IndexByte(base, '/'); i >= 0 {
			base = base[:i]
		}
		base = strings.TrimSuffix(base, st.ext)
		if base == last || strings.HasPrefix(f.Rel, last+"/") {
			continue
		}
		keptFiles = append(keptFiles, f)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == last {
			appendMap(stayed, root.Content[i], root.Content[i+1])
			st.keep(keyDisplay(root.Content[i]), UnpackReasonValueStyle, "its tag can't be kept without a key in the parent file")
			break
		}
	}
	return keptFiles, stayed
}

func unmatchedSplit(matched []bool, originals []string) error {
	for i, ok := range matched {
		if !ok {
			return unpackFail(ErrSplitPathUnmatched, fmt.Sprintf("%s: %s did not match any key", ErrSplitPathUnmatched, originals[i]))
		}
	}
	return nil
}

func (st *planState) planMap(m *yaml.Node, path []string, display string, atRoot, splitOne bool) ([]plannedFile, []string, bool, *yaml.Node, error) {
	stayed := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	copyMapMeta(stayed, m)
	var files []plannedFile
	var extracted []string
	collisions := caseCollisions(m)
	lowerNames := map[string]string{}
	splitMark := len(st.plan.splits)
	keptMark := len(st.plan.kept)

	for i := 0; i+1 < len(m.Content); i += 2 {
		childFiles, name, err := st.planChild(m.Content[i], m.Content[i+1], path, display, atRoot, splitOne, collisions, lowerNames, stayed)
		if err != nil {
			return nil, nil, false, nil, err
		}
		files = append(files, childFiles...)
		if name != "" {
			extracted = append(extracted, name)
		}
	}
	if len(extracted) == 0 {
		if !atRoot && !childrenAreMaps(m) {
			st.plan.kept = st.plan.kept[:keptMark]
		}
		return nil, nil, false, stayed, nil
	}
	if !atRoot && len(stayed.Content) > 0 {
		files = append(files, plannedFile{Rel: "@" + st.ext, Node: stayed})
	}
	sort.Strings(extracted)
	if display != "" {
		childSplits := append([]UnpackSplit{}, st.plan.splits[splitMark:]...)
		parent := UnpackSplit{Path: display, Files: splitFilesRel(path, extracted), Kind: UnpackSplitMap}
		st.plan.splits = append(st.plan.splits[:splitMark], parent)
		st.plan.splits = append(st.plan.splits, childSplits...)
		st.plan.splitPaths[display] = true
		if levelReordered(m, stayed, extracted, st.ext) {
			st.plan.reordered = append(st.plan.reordered, display)
		}
	}
	return files, extracted, true, stayed, nil
}

func (st *planState) planChild(key, val *yaml.Node, path []string, display string, atRoot, splitOne bool, collisions map[string][]string, lowerNames map[string]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	childPath, childDisplay := childPathOf(path, display, key)
	open, childSplitOne := st.childOpen(childPath, splitOne)
	if !open {
		appendMap(stayed, key, val)
		st.keep(childDisplay, UnpackReasonNotSelected, "not selected by --split")
		return nil, "", nil
	}
	if reason, msg := extractBlockReason(key, val, lowerNames); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	if names := collisions[nameFold(key.Value)]; len(names) > 1 {
		sibling := names[0]
		if sibling == key.Value {
			sibling = names[1]
		}
		return st.stay(stayed, key, val, childDisplay, UnpackReasonUnsafeName, collisionMessage(key.Value, sibling)), "", nil
	}
	if atRoot || childSplitOne || hasDeeperSplit(childPath, st.specs) {
		return st.planFolderChild(key, val, childPath, childDisplay, atRoot, splitOne, childSplitOne, lowerNames, stayed)
	}
	return st.planFileChild(key, val, childDisplay, lowerNames, stayed)
}

func (st *planState) childOpen(path []string, splitOne bool) (bool, bool) {
	open, childSplitOne, matchIdx := shouldOpen(path, st.specs)
	for _, idx := range matchIdx {
		st.matched[idx] = true
	}
	if splitOne {
		open = true
	}
	if wildcardPrefix(path, st.specs) {
		open = true
		childSplitOne = true
	}
	return open, childSplitOne
}

func (st *planState) planFolderChild(key, val *yaml.Node, childPath []string, childDisplay string, atRoot, splitOne, childSplitOne bool, lowerNames map[string]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	if reason, msg := folderMapStayReason(val); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	deeperOne := childSplitOne || wildcardPrefix(childPath, st.specs)
	childFiles, _, wrote, _, err := st.planMap(val, childPath, childDisplay, false, deeperOne)
	if err != nil {
		return nil, "", err
	}
	if !wrote {
		return st.folderFallback(key, val, childDisplay, atRoot, splitOne, lowerNames, stayed)
	}
	prefixed := prefixFiles(key.Value, childFiles)
	lowerNames[nameFold(key.Value)] = key.Value
	return prefixed, key.Value + "/", nil
}

func (st *planState) folderFallback(key, val *yaml.Node, childDisplay string, atRoot, splitOne bool, lowerNames map[string]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	if !atRoot && splitOne {
		return st.planFileChild(key, val, childDisplay, lowerNames, stayed)
	}
	if childrenAreMaps(val) {
		appendMap(stayed, key, val)
		return nil, "", nil
	}
	return st.stay(stayed, key, val, childDisplay, UnpackReasonNotAMap, "no map children to split"), "", nil
}

func childrenAreMaps(m *yaml.Node) bool {
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	for i := 1; i < len(m.Content); i += 2 {
		if m.Content[i] != nil && m.Content[i].Kind == yaml.MappingNode {
			return true
		}
	}
	return false
}

func (st *planState) planFileChild(key, val *yaml.Node, childDisplay string, lowerNames map[string]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	if reason, msg := fileMapStayReason(val); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	name := key.Value + st.ext
	lowerNames[nameFold(key.Value)] = key.Value
	return []plannedFile{{Rel: name, Node: val}}, name, nil
}

func (st *planState) stay(dst, key, val *yaml.Node, path string, reason UnpackReason, msg string) []plannedFile {
	appendMap(dst, key, val)
	st.keep(path, reason, msg)
	return nil
}

func (st *planState) keep(path string, reason UnpackReason, msg string) {
	st.plan.kept = append(st.plan.kept, UnpackKept{Path: path, Reason: reason, Message: msg})
}

func childPathOf(path []string, display string, key *yaml.Node) ([]string, string) {
	childPath := append(append([]string{}, path...), key.Value)
	if display == "" {
		return childPath, keyDisplay(key)
	}
	return childPath, display + "." + keyDisplay(key)
}

func splitFilesRel(path []string, names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		folder := strings.HasSuffix(name, "/")
		base := strings.TrimSuffix(name, "/")
		parts := append(append([]string{}, path...), base)
		rel := strings.Join(parts, "/")
		if folder {
			rel += "/"
		}
		out[i] = rel
	}
	return out
}

func prefixFiles(dir string, files []plannedFile) []plannedFile {
	out := make([]plannedFile, len(files))
	for i, f := range files {
		f.Rel = filepath.ToSlash(filepath.Join(dir, f.Rel))
		out[i] = f
	}
	return out
}

func shouldOpen(path []string, specs [][]splitSeg) (open, splitOne bool, matched []int) {
	for i, spec := range specs {
		if splitPathMatches(path, spec) {
			open = true
			splitOne = true
			matched = append(matched, i)
			continue
		}
		if splitPathHasPrefix(path, spec) {
			open = true
			matched = append(matched, i)
			if spec[len(path)].kind == segWild {
				splitOne = true
			}
		}
	}
	return open, splitOne, matched
}

func wildcardPrefix(path []string, specs [][]splitSeg) bool {
	for _, spec := range specs {
		if splitPathHasPrefix(path, spec) && spec[len(path)].kind == segWild {
			return true
		}
	}
	return false
}

func hasDeeperSplit(path []string, specs [][]splitSeg) bool {
	for _, spec := range specs {
		if splitPathHasPrefix(path, spec) {
			return true
		}
	}
	return false
}

func levelReordered(m, stayed *yaml.Node, extracted []string, ext string) bool {
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	var parentKeys, names []string
	if stayed != nil && stayed.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(stayed.Content); i += 2 {
			parentKeys = append(parentKeys, stayed.Content[i].Value)
		}
	}
	for _, name := range extracted {
		name = strings.TrimSuffix(name, "/")
		name = strings.TrimSuffix(name, ext)
		names = append(names, name)
	}
	sort.Strings(names)
	order := append(parentKeys, names...)
	var orig []string
	for i := 0; i+1 < len(m.Content); i += 2 {
		orig = append(orig, m.Content[i].Value)
	}
	if len(order) != len(orig) {
		return true
	}
	for i := range orig {
		if orig[i] != order[i] {
			return true
		}
	}
	return false
}

func dedupeReorders(plan *unpackPlan) {
	seen := map[string]bool{}
	var out []string
	for _, r := range plan.reordered {
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	plan.reordered = out
}
