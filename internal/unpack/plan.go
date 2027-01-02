package unpack

import (
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/filetree"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
	"path/filepath"
	"sort"
	"strings"
)

// plannedFile is one file the planner intends to write.
type plannedFile struct {
	Rel  string
	Node *yaml.Node
}

type unpackPlan struct {
	files         []plannedFile
	kept          []Kept
	splits        []Split
	reordered     []string
	reorderedRoot *yaml.Node // the input with its keys in the order pack writes them
	emptyRoot     bool
	hasInclude    bool
	ext           string
}

type planState struct {
	ext       string
	specs     [][]SplitSeg
	matched   []bool
	plan      *unpackPlan
	aliasKeep map[string]string
	log       logger.Logger
}

type aliasOrderKeep struct {
	path    string
	message string
}

// retryAliasOrder plans the split, then keeps any entry that would pack an
// alias before its anchor and plans again. Each pass keeps at least one more
// key in a parent file, so the loop ends.
func retryAliasOrder(root *yaml.Node, ext string, specs [][]SplitSeg, originals []string, log logger.Logger) (*unpackPlan, error) {
	if log == nil {
		log = logger.Nop()
	}
	aliasKeep := map[string]string{}
	for {
		plan, err := planOnce(root, ext, specs, originals, aliasKeep, log)
		if err != nil {
			return nil, err
		}
		conflicts := newPlanIndex(plan).aliasConflicts(root, "", "")
		if len(conflicts) == 0 {
			logPlan(log, plan)
			return plan, nil
		}
		if !recordAliasOrderKeeps(aliasKeep, conflicts, log) {
			// Every conflicting path was already kept, yet a conflict remains.
			// That should not happen: each pass keeps at least one new key.
			// The error stays because a stuck retry must not loop forever.
			return nil, fmt.Errorf("%w: a cross-file alias would pack before its anchor", ErrUnpackSelfCheck)
		}
	}
}

// recordAliasOrderKeeps adds newly found alias-order keeps. It reports whether
// this pass kept at least one more key.
func recordAliasOrderKeeps(aliasKeep map[string]string, conflicts []aliasOrderKeep, log logger.Logger) bool {
	added := false
	for _, c := range conflicts {
		if _, ok := aliasKeep[c.path]; ok {
			continue
		}
		aliasKeep[c.path] = c.message
		added = true
		log.Debugf("keep %s: %s", c.path, c.message)
	}
	return added
}

func planOnce(root *yaml.Node, ext string, specs [][]SplitSeg, originals []string, aliasKeep map[string]string, log logger.Logger) (*unpackPlan, error) {
	st := &planState{
		ext:       ext,
		specs:     specs,
		matched:   make([]bool, len(specs)),
		aliasKeep: aliasKeep,
		log:       log,
		plan: &unpackPlan{
			hasInclude: filetree.HasInclude(root),
			ext:        ext,
			kept:       []Kept{},
			splits:     []Split{},
			reordered:  []string{},
		},
	}
	if emptyRootPlan(root, originals) {
		return planEmptyRoot(st, root, ext), nil
	}
	mapped, err := st.planMap(root, nil, "", true, false)
	if err != nil {
		return nil, err
	}
	if err := unmatchedSplit(st.matched, originals); err != nil {
		return nil, err
	}
	if !mapped.wrote {
		return planWholeRootFile(st, root, ext), nil
	}
	mapped = planRootTag(root, mapped, st)
	attachRootFiles(st, root, ext, mapped)
	finalizePlan(root, st.plan)
	return st.plan, nil
}

func defaultSplit(originals []string) bool {
	return len(originals) == 1 && originals[0] == "*"
}

// emptyRootPlan reports whether the input is an empty map split with the
// default --split. That case writes one parent @ file and sets EmptyRoot.
func emptyRootPlan(root *yaml.Node, originals []string) bool {
	return root.Kind == yaml.MappingNode && len(root.Content) == 0 && defaultSplit(originals)
}

func planEmptyRoot(st *planState, root *yaml.Node, ext string) *unpackPlan {
	st.plan.files = []plannedFile{{Rel: filetree.ParentFileName(ext), Node: root}}
	st.plan.emptyRoot = true
	st.plan.reorderedRoot = root
	return st.plan
}

// planWholeRootFile is the planned outcome when the root map extracted
// nothing: write the original root as one parent @ file.
func planWholeRootFile(st *planState, root *yaml.Node, ext string) *unpackPlan {
	st.plan.files = []plannedFile{{Rel: filetree.ParentFileName(ext), Node: root}}
	finalizePlan(root, st.plan)
	return st.plan
}

func rootTagNeedsParent(root, stayed *yaml.Node) bool {
	// stayed is the parent map planMap built. The nil checks stay because
	// this helper is also used when deciding whether to write that parent file.
	return root != nil && root.Tag != "" && root.Tag != "!!map" && stayed != nil
}

// planRootTag is the planned outcome for an explicit root tag. The tag cannot
// live on a folder, so it stays on a parent @ file. If that parent would be
// empty, pack would drop it, so one extracted key stays with the tag.
func planRootTag(root *yaml.Node, mapped mapPlan, st *planState) mapPlan {
	if !rootTagNeedsParent(root, mapped.stayed) || len(mapped.stayed.Content) > 0 || mapped.stayed.HeadComment != "" {
		return mapped
	}
	// planOnce calls planRootTag only after mapped.wrote, and planMap sets
	// wrote only when extracted is non-empty. The last extracted name is
	// therefore always present.
	last := strings.TrimSuffix(mapped.extracted[len(mapped.extracted)-1], "/")
	var keptFiles []plannedFile
	for _, f := range mapped.files {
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
			appendMap(mapped.stayed, root.Content[i], root.Content[i+1])
			st.recordKept(JoinPath("", root.Content[i]), ReasonValueStyle, "its tag can't be kept without a key in the parent file")
			break
		}
	}
	mapped.files = keptFiles
	return mapped
}

func attachRootFiles(st *planState, root *yaml.Node, ext string, mapped mapPlan) {
	st.plan.files = append(st.plan.files, mapped.files...)
	// planMap always returns a stayed map. The nil check stays because this
	// helper does not reconstruct that node.
	if mapped.stayed != nil && (len(mapped.stayed.Content) > 0 || mapped.stayed.HeadComment != "" || rootTagNeedsParent(root, mapped.stayed)) {
		st.plan.files = append(st.plan.files, plannedFile{Rel: filetree.ParentFileName(ext), Node: mapped.stayed})
	}
}

func unmatchedSplit(matched []bool, originals []string) error {
	for i, ok := range matched {
		if !ok {
			return unpackFail(ErrSplitPathUnmatched, fmt.Sprintf("%s: %s did not match any key", ErrSplitPathUnmatched, originals[i]))
		}
	}
	return nil
}

// mapPlan is the outcome of planning one map: the files it produced, the names
// it extracted, whether anything was written, and the parent map of keys that stayed.
type mapPlan struct {
	files     []plannedFile
	extracted []string
	wrote     bool
	stayed    *yaml.Node
}

func (st *planState) planMap(m *yaml.Node, path []string, display string, atRoot, splitOne bool) (mapPlan, error) {
	stayed := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	copyMapMeta(stayed, m)
	var files []plannedFile
	var extracted []string
	collisions := nameCollisions(m, st.ext)
	keptMark := len(st.plan.kept)

	for i := 0; i+1 < len(m.Content); i += 2 {
		childFiles, name, err := st.planChild(m.Content[i], m.Content[i+1], path, display, atRoot, splitOne, collisions, stayed)
		if err != nil {
			return mapPlan{}, err
		}
		files = append(files, childFiles...)
		if name != "" {
			extracted = append(extracted, name)
		}
	}
	if len(extracted) == 0 {
		st.dropChildKeepsWhenParentStaysWhole(m, atRoot, keptMark)
		return mapPlan{stayed: stayed}, nil
	}
	if !atRoot && len(stayed.Content) > 0 {
		files = append(files, plannedFile{Rel: filetree.ParentFileName(st.ext), Node: stayed})
	}
	sort.Strings(extracted)
	return mapPlan{files: files, extracted: extracted, wrote: true, stayed: stayed}, nil
}

func (st *planState) planChild(key, val *yaml.Node, path []string, display string, atRoot, splitOne bool, collisions map[string][]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	childPath, childDisplay := childPathOf(path, display, key)
	match := st.matchSplit(childPath, splitOne)
	if files, name, kept := st.keepBlockedChild(key, val, childDisplay, match, collisions, stayed); kept {
		return files, name, nil
	}
	if atRoot || match.splitOne || match.deeper {
		return st.planFolderChild(key, val, childPath, childDisplay, atRoot, splitOne, match.splitOne, stayed)
	}
	return st.planFileChild(key, val, childDisplay, stayed)
}

// keepBlockedChild keeps a child that --split did not open, or that cannot
// become a file or folder. kept is false when planning should extract it.
func (st *planState) keepBlockedChild(key, val *yaml.Node, childDisplay string, match splitMatch, collisions map[string][]string, stayed *yaml.Node) ([]plannedFile, string, bool) {
	if !match.open {
		appendMap(stayed, key, val)
		st.recordKept(childDisplay, ReasonNotSelected, "not selected by --split")
		return nil, "", true
	}
	if msg, ok := st.aliasKeep[childDisplay]; ok {
		return st.keepInParent(stayed, key, val, childDisplay, ReasonAliasOrder, msg), "", true
	}
	if reason, msg := extractBlockReason(key, val); reason != "" {
		return st.keepInParent(stayed, key, val, childDisplay, reason, msg), "", true
	}
	if names := collisions[nameFold(key.Value)]; len(names) > 1 {
		sibling := names[0]
		if sibling == key.Value {
			sibling = names[1]
		}
		return st.keepInParent(stayed, key, val, childDisplay, ReasonNameCollision, collisionMessage(key.Value, sibling)), "", true
	}
	return nil, "", false
}

type splitMatch struct {
	open     bool
	splitOne bool
	deeper   bool
}

// matchSplit reports how --split applies to path. A parent split-one opens
// every child. A wildcard prefix opens the child and splits it one level.
func (st *planState) matchSplit(path []string, splitOne bool) splitMatch {
	var match splitMatch
	for i, spec := range st.specs {
		if splitPathMatches(path, spec) {
			match.open = true
			match.splitOne = true
			st.matched[i] = true
			continue
		}
		if !splitPathHasPrefix(path, spec) {
			continue
		}
		match.open = true
		match.deeper = true
		if spec[len(path)].Kind == SegWild {
			match.splitOne = true
		}
	}
	if splitOne {
		match.open = true
	}
	return match
}

func (st *planState) planFolderChild(key, val *yaml.Node, childPath []string, childDisplay string, atRoot, splitOne, childSplitOne bool, stayed *yaml.Node) ([]plannedFile, string, error) {
	if reason, msg := folderMapKeepReason(val); reason != "" {
		return st.keepInParent(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	keptMark := len(st.plan.kept)
	child, err := st.planMap(val, childPath, childDisplay, false, childSplitOne)
	if err != nil {
		return nil, "", err
	}
	if !child.wrote {
		return st.planUnwrittenFolder(key, val, childDisplay, atRoot, splitOne, stayed)
	}
	lost, err := losesComment(child.stayed)
	if err != nil {
		return nil, "", err
	}
	if lost {
		st.dropNestedKeeps(keptMark)
		return st.keepInParent(stayed, key, val, childDisplay, ReasonComment, "a folder would lose a comment inside it"), "", nil
	}
	return prefixFiles(key.Value, child.files), key.Value + "/", nil
}

// planUnwrittenFolder is the planned outcome when a folder child extracted
// nothing. A nested split-one child is planned as a file. Otherwise the map
// stays whole, either because no child could be split or because it has no
// map children.
func (st *planState) planUnwrittenFolder(key, val *yaml.Node, childDisplay string, atRoot, splitOne bool, stayed *yaml.Node) ([]plannedFile, string, error) {
	if !atRoot && splitOne {
		return st.planFileChild(key, val, childDisplay, stayed)
	}
	if childrenAreMaps(val) {
		return st.keepInParent(stayed, key, val, childDisplay, ReasonNotExtracted, "no child could be split"), "", nil
	}
	return st.keepInParent(stayed, key, val, childDisplay, ReasonNoMapChildren, "no map children to split"), "", nil
}

// dropChildKeepsWhenParentStaysWhole discards child Kept records when a nested
// map extracted nothing and has no map children. The parent then stays whole,
// so those child records are not part of the result.
func (st *planState) dropChildKeepsWhenParentStaysWhole(m *yaml.Node, atRoot bool, keptMark int) {
	if !atRoot && !childrenAreMaps(m) {
		st.dropNestedKeeps(keptMark)
	}
}

func (st *planState) dropNestedKeeps(keptMark int) {
	st.plan.kept = st.plan.kept[:keptMark]
}

func childrenAreMaps(m *yaml.Node) bool {
	// Callers pass mapping values. The guard stays because a nil or non-map
	// node is not proven impossible if a later caller skips extractBlockReason.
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

func (st *planState) planFileChild(key, val *yaml.Node, childDisplay string, stayed *yaml.Node) ([]plannedFile, string, error) {
	if len(key.Value)+len(st.ext) > 255 {
		return st.keepInParent(stayed, key, val, childDisplay, ReasonUnsafeName, "unsafe file name"), "", nil
	}
	if reason, msg := fileMapKeepReason(val); reason != "" {
		return st.keepInParent(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	lost, err := losesComment(val)
	if err != nil {
		return nil, "", err
	}
	if lost {
		return st.keepInParent(stayed, key, val, childDisplay, ReasonComment, "a file would lose a comment inside it"), "", nil
	}
	name := key.Value + st.ext
	return []plannedFile{{Rel: name, Node: val}}, name, nil
}

// keepInParent leaves key and val in the parent map and records why.
func (st *planState) keepInParent(dst, key, val *yaml.Node, path string, reason Reason, msg string) []plannedFile {
	appendMap(dst, key, val)
	st.recordKept(path, reason, msg)
	return nil
}

func (st *planState) recordKept(path string, reason Reason, msg string) {
	st.plan.kept = append(st.plan.kept, Kept{Path: path, Reason: reason, Message: msg})
}

func childPathOf(path []string, display string, key *yaml.Node) ([]string, string) {
	return append(append([]string{}, path...), key.Value), JoinPath(display, key)
}

func prefixFiles(dir string, files []plannedFile) []plannedFile {
	out := make([]plannedFile, len(files))
	for i, f := range files {
		f.Rel = filepath.ToSlash(filepath.Join(dir, f.Rel))
		out[i] = f
	}
	return out
}

func logPlan(log logger.Logger, plan *unpackPlan) {
	for _, s := range plan.splits {
		log.Debugf("split %s into %s", mapLabel(s.Path), strings.Join(s.Files, ", "))
	}
	for _, k := range plan.kept {
		log.Debugf("kept %s: %s", k.Path, k.Message)
	}
	for _, path := range plan.reordered {
		log.Debugf("reorder %s", mapLabel(path))
	}
}

// planIndex looks up planned files by path and the folders they imply.
type planIndex struct {
	files   map[string]*yaml.Node
	folders map[string]bool
	ext     string
}

func newPlanIndex(plan *unpackPlan) planIndex {
	idx := planIndex{files: map[string]*yaml.Node{}, folders: map[string]bool{}, ext: plan.ext}
	for _, f := range plan.files {
		idx.files[f.Rel] = f.Node
		for i, c := range f.Rel {
			if c == '/' {
				idx.folders[f.Rel[:i+1]] = true
			}
		}
	}
	return idx
}

// packEntry is one file or folder that pack reads for an opened map. The parent
// @ file has a nil key, and its node is the map of keys that stayed.
type packEntry struct {
	packName string
	path     string
	key      *yaml.Node
	node     *yaml.Node
	folder   bool
}

// entries lists the files and folders that map m became, in the order pack reads
// them. path is m's --split path and prefix is its folder, ending with /.
func (idx planIndex) entries(m *yaml.Node, path, prefix string) []packEntry {
	var out []packEntry
	parent := filetree.ParentFileName(idx.ext)
	if stayed, ok := idx.files[prefix+parent]; ok {
		out = append(out, packEntry{packName: parent, node: stayed})
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		e := packEntry{packName: key.Value, path: JoinPath(path, key), key: key, node: val}
		if idx.folders[prefix+key.Value+"/"] {
			e.folder = true
		} else if fileName := key.Value + idx.ext; filetree.KeyFromFileName(fileName) == key.Value {
			if _, ok := idx.files[prefix+fileName]; !ok {
				continue
			}
			e.packName = fileName
		} else {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return filetree.PathLess(out[i].packName, out[j].packName)
	})
	return out
}

// reorderedMap returns a copy of m with its keys in the order pack writes them.
func (idx planIndex) reorderedMap(m *yaml.Node, path, prefix string) *yaml.Node {
	out := *m
	out.Content = nil
	for _, e := range idx.entries(m, path, prefix) {
		switch {
		case e.key == nil:
			out.Content = append(out.Content, e.node.Content...)
		case e.folder:
			appendMap(&out, e.key, idx.reorderedMap(e.node, e.path, prefix+e.packName+"/"))
		default:
			appendMap(&out, e.key, e.node)
		}
	}
	return &out
}

// finalizePlan derives the reported splits and reorders from the planned files.
func finalizePlan(root *yaml.Node, plan *unpackPlan) {
	idx := newPlanIndex(plan)
	plan.reorderedRoot = idx.reorderedMap(root, "", "")
	idx.describe(root, plan.reorderedRoot, "", "", plan)
}

func (idx planIndex) describe(m, reordered *yaml.Node, path, prefix string, plan *unpackPlan) {
	entries := idx.entries(m, path, prefix)
	var names []string
	for _, e := range entries {
		switch {
		case e.folder:
			names = append(names, prefix+e.packName+"/")
		case e.key != nil:
			names = append(names, prefix+e.packName)
		}
	}
	if len(names) == 0 {
		return
	}
	plan.splits = append(plan.splits, Split{Path: path, Files: names, Kind: SplitMap})
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i] != reordered.Content[i] {
			plan.reordered = append(plan.reordered, path)
			break
		}
	}
	for _, e := range entries {
		if e.folder {
			idx.describe(e.node, mapValue(reordered, e.key), e.path, prefix+e.packName+"/", plan)
		}
	}
}

func mapValue(m, key *yaml.Node) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i] == key {
			return m.Content[i+1]
		}
	}
	// describe looks up folder keys that reorderedMap copied from the same
	// node pointers. A miss is kept as a nil return rather than a panic.
	return nil
}

// aliasConflicts returns the entries that must stay in a parent @ file because
// pack would otherwise read an alias before the anchor it uses.
func (idx planIndex) aliasConflicts(m *yaml.Node, path, prefix string) []aliasOrderKeep {
	var out []aliasOrderKeep
	entries := idx.entries(m, path, prefix)
	for _, e := range entries {
		if e.folder {
			out = append(out, idx.aliasConflicts(e.node, e.path, prefix+e.packName+"/")...)
		}
	}
	anchorAt := map[string]int{}
	for i, e := range entries {
		walkNode(e.node, func(n *yaml.Node) {
			if _, ok := anchorAt[n.Anchor]; n.Anchor != "" && !ok {
				anchorAt[n.Anchor] = i
			}
		})
	}
	for i, user := range entries {
		walkNode(user.node, func(n *yaml.Node) {
			if n.Kind != yaml.AliasNode {
				return
			}
			name := aliasName(n)
			if at, ok := anchorAt[name]; ok && at > i {
				out = append(out, idx.keepForAlias(entries[at], user, name, path))
			}
		})
	}
	return out
}

// keepForAlias picks which side of a conflict stays in the parent @ file: the
// entry with the anchor if that file packs before the alias, or else the entry
// with the alias.
func (idx planIndex) keepForAlias(owner, user packEntry, name, path string) aliasOrderKeep {
	ownerPath := entryPath(owner, path, func(n *yaml.Node) bool { return n.Anchor == name })
	userPath := entryPath(user, path, func(n *yaml.Node) bool { return n.Kind == yaml.AliasNode && aliasName(n) == name })
	if owner.key != nil && (user.key == nil || filetree.PathLess(filetree.ParentFileName(idx.ext), user.packName)) {
		return aliasOrderKeep{path: ownerPath, message: fmt.Sprintf("its anchor is used by %s, which packs earlier", userPath)}
	}
	return aliasOrderKeep{path: userPath, message: fmt.Sprintf("its alias would pack before the anchor in %s", ownerPath)}
}

// entryPath names an entry in a message. For the parent @ file that is the first
// key that holds a matching node.
func entryPath(e packEntry, path string, match func(*yaml.Node) bool) string {
	if e.key != nil {
		return e.path
	}
	for i := 0; i+1 < len(e.node.Content); i += 2 {
		found := false
		check := func(n *yaml.Node) { found = found || match(n) }
		walkNode(e.node.Content[i], check)
		walkNode(e.node.Content[i+1], check)
		if found {
			return JoinPath(path, e.node.Content[i])
		}
	}
	return e.packName
}

func aliasName(n *yaml.Node) string {
	// The decoder usually fills Value. The Alias pointer is kept for a node
	// whose alias name is only on that pointer.
	if n.Value == "" && n.Alias != nil {
		return n.Alias.Anchor
	}
	return n.Value
}

func walkNode(n *yaml.Node, fn func(*yaml.Node)) {
	// Mapping content can theoretically hold a nil child. Keep the guard.
	if n == nil {
		return
	}
	fn(n)
	for _, c := range n.Content {
		walkNode(c, fn)
	}
}

// SplitSegKind is the kind of one --split path segment.
type SplitSegKind int

const (
	SegField SplitSegKind = iota
	SegWild
	SegGroupBy
	SegPositional
)

// SplitSeg is one segment of a --split path.
// Field and wild segments match map keys. Group-by and positional segments
// are the list forms groups[name], rules[labels.severity] and items[].
type SplitSeg struct {
	Kind SplitSegKind
	Key  string
}

func (s SplitSeg) matches(key string) bool {
	switch s.Kind {
	case SegWild:
		return true
	case SegField:
		return s.Key == key
	default:
		// List forms parse and are rejected before planning. They stay for
		// later list splitting, and they never match a map key.
		return false
	}
}

// ParseSplitPath parses a dotted --split path into a segment AST.
// Each segment is a field, *, a quoted field in brackets, a group-by list
// form, or a positional list form. List forms parse here and are rejected
// in Unpack before planning.
func ParseSplitPath(path string) ([]SplitSeg, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrInvalidSplitPath)
	}
	var segs []SplitSeg
	rest := path
	needSeg := true
	for rest != "" {
		seg, next, nextNeed, err := parseSplitToken(path, rest, needSeg)
		if err != nil {
			return nil, err
		}
		if seg != nil {
			segs = append(segs, *seg)
		}
		rest = next
		needSeg = nextNeed
	}
	if needSeg || len(segs) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return segs, nil
}

func parseSplitToken(path, rest string, needSeg bool) (*SplitSeg, string, bool, error) {
	if rest[0] == '.' {
		if needSeg || len(rest) == 1 {
			return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
		}
		return nil, rest[1:], true, nil
	}
	if rest[0] == '[' {
		seg, next, err := parseBracketSeg(path, rest)
		if err != nil {
			return nil, "", false, err
		}
		return &seg, next, false, nil
	}
	if !needSeg {
		return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if rest[0] == '*' {
		seg := SplitSeg{Kind: SegWild}
		return &seg, rest[1:], false, nil
	}
	end := strings.IndexAny(rest, ".[")
	if end < 0 {
		end = len(rest)
	}
	key := rest[:end]
	if key == "" || key == "**" {
		return nil, "", false, fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	seg := SplitSeg{Kind: SegField, Key: key}
	return &seg, rest[end:], false, nil
}

func parseBracketSeg(path, rest string) (SplitSeg, string, error) {
	inner := rest[1:]
	if inner == "" {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	if inner[0] == ']' {
		return SplitSeg{Kind: SegPositional}, inner[1:], nil
	}
	if inner[0] == '"' || inner[0] == '\'' {
		return parseQuotedField(path, inner)
	}
	end := strings.IndexByte(inner, ']')
	if end < 0 {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := inner[:end]
	if key == "" {
		return SplitSeg{Kind: SegPositional}, inner[end+1:], nil
	}
	return SplitSeg{Kind: SegGroupBy, Key: key}, inner[end+1:], nil
}

func parseQuotedField(path, quoted string) (SplitSeg, string, error) {
	quote := quoted[0]
	end := strings.IndexByte(quoted[1:], quote)
	if end < 0 {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	key := quoted[1 : 1+end]
	after := quoted[1+end+1:]
	if !strings.HasPrefix(after, "]") {
		return SplitSeg{}, "", fmt.Errorf("%w: %q", ErrInvalidSplitPath, path)
	}
	return SplitSeg{Kind: SegField, Key: key}, after[1:], nil
}

func splitPathMatches(path []string, spec []SplitSeg) bool {
	if len(path) != len(spec) {
		return false
	}
	for i, seg := range spec {
		if !seg.matches(path[i]) {
			return false
		}
	}
	return true
}

func splitPathHasPrefix(path []string, spec []SplitSeg) bool {
	if len(path) >= len(spec) {
		return false
	}
	for i, key := range path {
		if !spec[i].matches(key) {
			return false
		}
	}
	return true
}
