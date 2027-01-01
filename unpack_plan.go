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
type plannedFile struct {
	Rel  string
	Node *yaml.Node
}

type unpackPlan struct {
	files      []plannedFile
	kept       []UnpackKept
	splits     []UnpackSplit
	reordered  []string
	packed     *yaml.Node // the input with its keys in the order pack writes them
	emptyRoot  bool
	hasInclude bool
	ext        string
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
	// Each pass keeps at least one more key in a parent file, so this ends.
	for {
		plan, err := planUnpackOnce(root, ext, specs, originals, forceStay, log)
		if err != nil {
			return nil, err
		}
		conflicts := newPlanIndex(plan).aliasConflicts(root, "", "")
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
}

func planUnpackOnce(root *yaml.Node, ext string, specs [][]splitSeg, originals []string, forceStay map[string]string, log Logger) (*unpackPlan, error) {
	st := &planState{
		ext:       ext,
		specs:     specs,
		matched:   make([]bool, len(specs)),
		forceStay: forceStay,
		log:       log,
		plan: &unpackPlan{
			hasInclude: filetree.HasInclude(root),
			ext:        ext,
			kept:       []UnpackKept{},
			splits:     []UnpackSplit{},
			reordered:  []string{},
		},
	}
	if root.Kind == yaml.MappingNode && len(root.Content) == 0 && defaultSplit(originals) {
		st.plan.files = []plannedFile{{Rel: filetree.ParentFileName(ext), Node: root}}
		st.plan.emptyRoot = true
		st.plan.packed = root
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
		st.plan.files = []plannedFile{{Rel: filetree.ParentFileName(ext), Node: root}}
		finalizePlan(root, st.plan)
		return st.plan, nil
	}
	files, stayed = keepRootTag(root, files, stayed, extracted, st)
	st.plan.files = append(st.plan.files, files...)
	if stayed != nil && (len(stayed.Content) > 0 || stayed.HeadComment != "" || rootTagNeedsParent(root, stayed)) {
		st.plan.files = append(st.plan.files, plannedFile{Rel: filetree.ParentFileName(ext), Node: stayed})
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
			st.keep(joinPath("", root.Content[i]), UnpackReasonValueStyle, "its tag can't be kept without a key in the parent file")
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
	collisions := nameCollisions(m, st.ext)
	keptMark := len(st.plan.kept)

	for i := 0; i+1 < len(m.Content); i += 2 {
		childFiles, name, err := st.planChild(m.Content[i], m.Content[i+1], path, display, atRoot, splitOne, collisions, stayed)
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
		files = append(files, plannedFile{Rel: filetree.ParentFileName(st.ext), Node: stayed})
	}
	sort.Strings(extracted)
	return files, extracted, true, stayed, nil
}

func (st *planState) planChild(key, val *yaml.Node, path []string, display string, atRoot, splitOne bool, collisions map[string][]string, stayed *yaml.Node) ([]plannedFile, string, error) {
	childPath, childDisplay := childPathOf(path, display, key)
	open, childSplitOne := st.childOpen(childPath, splitOne)
	if !open {
		appendMap(stayed, key, val)
		st.keep(childDisplay, UnpackReasonNotSelected, "not selected by --split")
		return nil, "", nil
	}
	if msg, ok := st.forceStay[childDisplay]; ok {
		return st.stay(stayed, key, val, childDisplay, UnpackReasonAliasOrder, msg), "", nil
	}
	if reason, msg := extractBlockReason(key, val); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	if names := collisions[nameFold(key.Value)]; len(names) > 1 {
		sibling := names[0]
		if sibling == key.Value {
			sibling = names[1]
		}
		return st.stay(stayed, key, val, childDisplay, UnpackReasonNameCollision, collisionMessage(key.Value, sibling)), "", nil
	}
	if atRoot || childSplitOne || hasDeeperSplit(childPath, st.specs) {
		return st.planFolderChild(key, val, childPath, childDisplay, atRoot, splitOne, childSplitOne, stayed)
	}
	return st.planFileChild(key, val, childDisplay, stayed)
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

func (st *planState) planFolderChild(key, val *yaml.Node, childPath []string, childDisplay string, atRoot, splitOne, childSplitOne bool, stayed *yaml.Node) ([]plannedFile, string, error) {
	if reason, msg := folderMapStayReason(val); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	deeperOne := childSplitOne || wildcardPrefix(childPath, st.specs)
	keptMark := len(st.plan.kept)
	childFiles, _, wrote, childStayed, err := st.planMap(val, childPath, childDisplay, false, deeperOne)
	if err != nil {
		return nil, "", err
	}
	if !wrote {
		return st.folderFallback(key, val, childDisplay, atRoot, splitOne, stayed)
	}
	lost, err := losesComment(childStayed)
	if err != nil {
		return nil, "", err
	}
	if lost {
		st.plan.kept = st.plan.kept[:keptMark]
		return st.stay(stayed, key, val, childDisplay, UnpackReasonComment, "a folder would lose a comment inside it"), "", nil
	}
	return prefixFiles(key.Value, childFiles), key.Value + "/", nil
}

func (st *planState) folderFallback(key, val *yaml.Node, childDisplay string, atRoot, splitOne bool, stayed *yaml.Node) ([]plannedFile, string, error) {
	if !atRoot && splitOne {
		return st.planFileChild(key, val, childDisplay, stayed)
	}
	if childrenAreMaps(val) {
		appendMap(stayed, key, val)
		return nil, "", nil
	}
	return st.stay(stayed, key, val, childDisplay, UnpackReasonNoMapChildren, "no map children to split"), "", nil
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

func (st *planState) planFileChild(key, val *yaml.Node, childDisplay string, stayed *yaml.Node) ([]plannedFile, string, error) {
	if len(key.Value)+len(st.ext) > 255 {
		return st.stay(stayed, key, val, childDisplay, UnpackReasonUnsafeName, "unsafe file name"), "", nil
	}
	if reason, msg := fileMapStayReason(val); reason != "" {
		return st.stay(stayed, key, val, childDisplay, reason, msg), "", nil
	}
	lost, err := losesComment(val)
	if err != nil {
		return nil, "", err
	}
	if lost {
		return st.stay(stayed, key, val, childDisplay, UnpackReasonComment, "a file would lose a comment inside it"), "", nil
	}
	name := key.Value + st.ext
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
	return append(append([]string{}, path...), key.Value), joinPath(display, key)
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
		e := packEntry{packName: key.Value, path: joinPath(path, key), key: key, node: val}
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

// packedMap returns a copy of m with its keys in the order pack writes them.
func (idx planIndex) packedMap(m *yaml.Node, path, prefix string) *yaml.Node {
	out := *m
	out.Content = nil
	for _, e := range idx.entries(m, path, prefix) {
		switch {
		case e.key == nil:
			out.Content = append(out.Content, e.node.Content...)
		case e.folder:
			appendMap(&out, e.key, idx.packedMap(e.node, e.path, prefix+e.packName+"/"))
		default:
			appendMap(&out, e.key, e.node)
		}
	}
	return &out
}

// finalizePlan derives the reported splits and reorders from the planned files.
func finalizePlan(root *yaml.Node, plan *unpackPlan) {
	idx := newPlanIndex(plan)
	plan.packed = idx.packedMap(root, "", "")
	idx.describe(root, plan.packed, "", "", plan)
}

func (idx planIndex) describe(m, packed *yaml.Node, path, prefix string, plan *unpackPlan) {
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
	plan.splits = append(plan.splits, UnpackSplit{Path: path, Files: names, Kind: UnpackSplitMap})
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i] != packed.Content[i] {
			plan.reordered = append(plan.reordered, path)
			break
		}
	}
	for _, e := range entries {
		if e.folder {
			idx.describe(e.node, mapValue(packed, e.key), e.path, prefix+e.packName+"/", plan)
		}
	}
}

func mapValue(m, key *yaml.Node) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i] == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// aliasConflicts returns the entries that must stay in a parent @ file because
// pack would otherwise read an alias before the anchor it uses.
func (idx planIndex) aliasConflicts(m *yaml.Node, path, prefix string) []stayForce {
	var out []stayForce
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
func (idx planIndex) keepForAlias(owner, user packEntry, name, path string) stayForce {
	ownerPath := entryPath(owner, path, func(n *yaml.Node) bool { return n.Anchor == name })
	userPath := entryPath(user, path, func(n *yaml.Node) bool { return n.Kind == yaml.AliasNode && aliasName(n) == name })
	if owner.key != nil && (user.key == nil || filetree.PathLess(filetree.ParentFileName(idx.ext), user.packName)) {
		return stayForce{path: ownerPath, message: fmt.Sprintf("its anchor is used by %s, which packs earlier", userPath)}
	}
	return stayForce{path: userPath, message: fmt.Sprintf("its alias would pack before the anchor in %s", ownerPath)}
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
			return joinPath(path, e.node.Content[i])
		}
	}
	return e.packName
}

func aliasName(n *yaml.Node) string {
	if n.Value == "" && n.Alias != nil {
		return n.Alias.Anchor
	}
	return n.Value
}

func walkNode(n *yaml.Node, fn func(*yaml.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for _, c := range n.Content {
		walkNode(c, fn)
	}
}
