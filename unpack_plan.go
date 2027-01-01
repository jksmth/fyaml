package fyaml

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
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
	ext       string
	specs     [][]splitSeg
	matched   []bool
	plan      *unpackPlan
	forceStay map[string]string
	log       Logger
}

type stayForce struct {
	path    string
	message string
}

func planUnpack(root *yaml.Node, ext string, specs [][]splitSeg, originals []string, log Logger) (*unpackPlan, error) {
	if log == nil {
		log = logger.Nop()
	}
	forceStay := map[string]string{}
	limit := countNodeKeys(root) + 1
	for attempt := 0; attempt < limit; attempt++ {
		plan, err := planUnpackOnce(root, ext, specs, originals, forceStay, log)
		if err != nil {
			return nil, err
		}
		conflicts := aliasOrderConflicts(root, plan)
		if len(conflicts) == 0 {
			logPlan(log, plan)
			return plan, nil
		}
		added := false
		for _, c := range conflicts {
			if _, ok := forceStay[c.path]; ok {
				continue
			}
			forceStay[c.path] = c.message
			added = true
			log.Debugf("keep %s: %s", c.path, c.message)
		}
		if !added {
			return nil, fmt.Errorf("%w: a cross-file alias would pack before its anchor", ErrUnpackSelfCheck)
		}
	}
	return nil, fmt.Errorf("%w: a cross-file alias would pack before its anchor", ErrUnpackSelfCheck)
}

func countNodeKeys(n *yaml.Node) int {
	if n == nil {
		return 0
	}
	count := 0
	if n.Kind == yaml.MappingNode {
		count += len(n.Content) / 2
	}
	for _, c := range n.Content {
		count += countNodeKeys(c)
	}
	return count
}

func planUnpackOnce(root *yaml.Node, ext string, specs [][]splitSeg, originals []string, forceStay map[string]string, log Logger) (*unpackPlan, error) {
	st := &planState{
		ext:       ext,
		specs:     specs,
		matched:   make([]bool, len(specs)),
		forceStay: forceStay,
		log:       log,
		plan: &unpackPlan{
			hasInclude: nodeHasInclude(root),
			ext:        ext,
			splitPaths: map[string]bool{},
			kept:       []UnpackKept{},
			splits:     []UnpackSplit{},
			reordered:  []string{},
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
		finalizePlan(root, st.plan)
		return st.plan, nil
	}
	files, stayed = keepRootTag(root, files, stayed, extracted, st)
	st.plan.files = append(st.plan.files, files...)
	if stayed != nil && (len(stayed.Content) > 0 || stayed.HeadComment != "" || rootTagNeedsParent(root, stayed)) {
		st.plan.files = append(st.plan.files, plannedFile{Rel: "@" + ext, Node: stayed})
	}
	finalizePlan(root, st.plan)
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
	if msg, ok := st.forceStay[childDisplay]; ok {
		return st.stay(stayed, key, val, childDisplay, UnpackReasonAnchor, msg), "", nil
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
	if len(key.Value)+len(st.ext) > 255 {
		return st.stay(stayed, key, val, childDisplay, UnpackReasonUnsafeName, "unsafe file name"), "", nil
	}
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

func logPlan(log Logger, plan *unpackPlan) {
	for _, s := range plan.splits {
		log.Debugf("split %s into %s", s.Path, strings.Join(s.Files, ", "))
	}
	for _, k := range plan.kept {
		log.Debugf("kept %s: %s", k.Path, k.Message)
	}
	for _, path := range plan.reordered {
		log.Debugf("reorder %s", path)
	}
	if plan.rootReordered {
		log.Debugf("reorder top-level keys")
	}
}

type packEntry struct {
	packName string
	key      string
	folder   bool
	node     *yaml.Node
	display  string
}

func finalizePlan(root *yaml.Node, plan *unpackPlan) {
	plan.splits = []UnpackSplit{}
	plan.reordered = []string{}
	plan.rootReordered = false
	plan.splitPaths = map[string]bool{}
	if plan.emptyRoot || root == nil || root.Kind != yaml.MappingNode {
		return
	}
	files := plannedIndex(plan)
	deriveLevel(root, nil, "", "", plan, files)
	dedupeReorders(plan)
}

func plannedIndex(plan *unpackPlan) map[string]plannedFile {
	out := make(map[string]plannedFile, len(plan.files))
	for _, f := range plan.files {
		out[plannedPath(f)] = f
	}
	return out
}

func deriveLevel(m *yaml.Node, path []string, display, prefix string, plan *unpackPlan, files map[string]plannedFile) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	var extracted []string
	var entries []packEntry
	type folderChild struct {
		val          *yaml.Node
		path         []string
		display      string
		folderPrefix string
	}
	var folders []folderChild
	stayed := plannedNode(files, prefix+"@"+plan.ext)
	if stayed != nil && stayed.Kind == yaml.MappingNode && len(stayed.Content) > 0 {
		entries = append(entries, packEntry{packName: "@" + plan.ext, node: stayed})
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		val := m.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		childDisplay := keyDisplay(key)
		if display != "" {
			childDisplay = display + "." + childDisplay
		}
		folderPrefix := prefix + key.Value + "/"
		fileRel := prefix + key.Value + plan.ext
		if hasFolder(files, folderPrefix) {
			extracted = append(extracted, key.Value+"/")
			entries = append(entries, packEntry{packName: key.Value, key: key.Value, folder: true, node: val, display: childDisplay})
			folders = append(folders, folderChild{
				val:          val,
				path:         append(append([]string{}, path...), key.Value),
				display:      childDisplay,
				folderPrefix: folderPrefix,
			})
			continue
		}
		if f, ok := files[fileRel]; ok {
			extracted = append(extracted, key.Value+plan.ext)
			entries = append(entries, packEntry{packName: key.Value + plan.ext, key: key.Value, node: f.Node, display: childDisplay})
		}
	}
	if len(extracted) == 0 {
		return
	}
	sort.Strings(extracted)
	if display != "" {
		plan.splits = append(plan.splits, UnpackSplit{Path: display, Files: splitFilesRel(path, extracted), Kind: UnpackSplitMap})
	}
	if packedOrderDiffers(m, entries) {
		plan.splitPaths[display] = true
		if display == "" {
			plan.rootReordered = true
		} else {
			plan.reordered = append(plan.reordered, display)
		}
	}
	for _, folder := range folders {
		deriveLevel(folder.val, folder.path, folder.display, folder.folderPrefix, plan, files)
	}
}

func plannedNode(files map[string]plannedFile, rel string) *yaml.Node {
	if f, ok := files[rel]; ok {
		return f.Node
	}
	return nil
}

func hasFolder(files map[string]plannedFile, prefix string) bool {
	for rel := range files {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func packedOrderDiffers(m *yaml.Node, entries []packEntry) bool {
	order := packedKeyOrder(entries)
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

func packedKeyOrder(entries []packEntry) []string {
	sorted := append([]packEntry{}, entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return filetree.PathLess(sorted[i].packName, sorted[j].packName)
	})
	var order []string
	for _, e := range sorted {
		if e.key == "" && e.node != nil && e.node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(e.node.Content); i += 2 {
				order = append(order, e.node.Content[i].Value)
			}
			continue
		}
		if e.key != "" {
			order = append(order, e.key)
		}
	}
	return order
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
	if out == nil {
		out = []string{}
	}
	plan.reordered = out
}

func aliasOrderConflicts(root *yaml.Node, plan *unpackPlan) []stayForce {
	if root == nil || root.Kind != yaml.MappingNode || plan.emptyRoot {
		return nil
	}
	files := plannedIndex(plan)
	var out []stayForce
	collectAliasConflicts(root, nil, "", "", plan, files, &out)
	return out
}

func collectAliasConflicts(m *yaml.Node, path []string, display, prefix string, plan *unpackPlan, files map[string]plannedFile, out *[]stayForce) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	var entries []packEntry
	stayed := plannedNode(files, prefix+"@"+plan.ext)
	if stayed != nil && len(stayed.Content) > 0 {
		entries = append(entries, packEntry{packName: "@" + plan.ext, node: stayed, display: display})
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		val := m.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		childDisplay := keyDisplay(key)
		if display != "" {
			childDisplay = display + "." + childDisplay
		}
		folderPrefix := prefix + key.Value + "/"
		fileRel := prefix + key.Value + plan.ext
		if hasFolder(files, folderPrefix) {
			entries = append(entries, packEntry{packName: key.Value, key: key.Value, folder: true, node: val, display: childDisplay})
			childPath := append(append([]string{}, path...), key.Value)
			collectAliasConflicts(val, childPath, childDisplay, folderPrefix, plan, files, out)
			continue
		}
		if f, ok := files[fileRel]; ok {
			entries = append(entries, packEntry{packName: key.Value + plan.ext, key: key.Value, node: f.Node, display: childDisplay})
		}
	}
	if len(entries) < 2 {
		return
	}
	sorted := append([]packEntry{}, entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return filetree.PathLess(sorted[i].packName, sorted[j].packName)
	})
	anchorAt := map[string]int{}
	anchorEntry := map[string]packEntry{}
	for i, e := range sorted {
		for _, name := range nodeAnchors(e.node) {
			if _, ok := anchorAt[name]; !ok {
				anchorAt[name] = i
				anchorEntry[name] = e
			}
		}
	}
	for i, e := range sorted {
		for _, name := range nodeAliases(e.node) {
			at, ok := anchorAt[name]
			if !ok || at <= i {
				continue
			}
			owner := anchorEntry[name]
			force := placementForAlias(sorted, owner, e, name, display, plan.ext)
			if force.path != "" {
				*out = append(*out, force)
			}
		}
	}
}

func placementForAlias(sorted []packEntry, owner, user packEntry, alias, level, ext string) stayForce {
	userPath := aliasUserPath(user, alias, level, ext)
	ownerPath := aliasOwnerPath(owner, alias, level, ext)
	// Prefer keeping the anchor-defining entry in the parent @ file when that
	// file packs before the alias user.
	if owner.key != "" && parentPacksBefore(sorted, user) {
		return stayForce{
			path:    ownerPath,
			message: fmt.Sprintf("its anchor is used by %s, which packs earlier", userPath),
		}
	}
	if user.key != "" {
		return stayForce{
			path:    userPath,
			message: fmt.Sprintf("its alias would pack before the anchor in %s", ownerPath),
		}
	}
	if owner.key != "" {
		return stayForce{
			path:    ownerPath,
			message: fmt.Sprintf("its anchor is used by %s, which packs earlier", userPath),
		}
	}
	return stayForce{}
}

func aliasUserPath(user packEntry, alias, level, ext string) string {
	if user.key != "" {
		if user.display != "" {
			return user.display
		}
		return user.key
	}
	if path := aliasKeyPath(user.node, alias, level); path != "" {
		return path
	}
	return parentFileName(level, ext)
}

func aliasOwnerPath(owner packEntry, alias, level, ext string) string {
	if owner.key != "" {
		if owner.display != "" {
			return owner.display
		}
		return owner.key
	}
	if path := anchorKeyPath(owner.node, alias, level); path != "" {
		return path
	}
	return parentFileName(level, ext)
}

func parentFileName(level, ext string) string {
	name := "@" + ext
	if level == "" {
		return name
	}
	return level + "/" + name
}

func aliasKeyPath(n *yaml.Node, alias, level string) string {
	return findKeyPath(n, level, func(cur *yaml.Node) bool {
		if cur.Kind != yaml.AliasNode {
			return false
		}
		name := cur.Value
		if name == "" && cur.Alias != nil {
			name = cur.Alias.Anchor
		}
		return name == alias
	})
}

func anchorKeyPath(n *yaml.Node, alias, level string) string {
	return findKeyPath(n, level, func(cur *yaml.Node) bool {
		return cur.Anchor == alias
	})
}

func findKeyPath(n *yaml.Node, level string, match func(*yaml.Node) bool) string {
	if n == nil || n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		path := keyDisplay(key)
		if level != "" {
			path = level + "." + path
		}
		if nodeContains(val, match) || nodeContains(key, match) {
			return path
		}
	}
	return ""
}

func nodeContains(n *yaml.Node, match func(*yaml.Node) bool) bool {
	found := false
	walkNode(n, func(cur *yaml.Node) {
		if match(cur) {
			found = true
		}
	})
	return found
}

func parentPacksBefore(sorted []packEntry, user packEntry) bool {
	parentName := ""
	for _, e := range sorted {
		if e.key == "" {
			parentName = e.packName
			break
		}
	}
	if parentName == "" {
		// No parent file yet. An @ file would be added and packs before letter names,
		// but not before digits or '-'. Compare the would-be parent name with the user.
		parentName = "@.yml"
		if strings.HasSuffix(user.packName, ".yaml") {
			parentName = "@.yaml"
		}
	}
	return filetree.PathLess(parentName, user.packName)
}

func nodeAnchors(n *yaml.Node) []string {
	var out []string
	walkNode(n, func(cur *yaml.Node) {
		if cur.Anchor != "" {
			out = append(out, cur.Anchor)
		}
	})
	return out
}

func nodeAliases(n *yaml.Node) []string {
	var out []string
	walkNode(n, func(cur *yaml.Node) {
		if cur.Kind != yaml.AliasNode {
			return
		}
		name := cur.Value
		if name == "" && cur.Alias != nil {
			name = cur.Alias.Anchor
		}
		if name != "" {
			out = append(out, name)
		}
	})
	return out
}

func walkNode(n *yaml.Node, fn func(*yaml.Node)) {
	if n == nil {
		return
	}
	fn(n)
	if n.Kind == yaml.AliasNode {
		return
	}
	for _, c := range n.Content {
		walkNode(c, fn)
	}
}
