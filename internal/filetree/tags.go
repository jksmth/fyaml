package filetree

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// tags.go handles custom tags: every tag that is not a core tag, such as !Ref, !!set or
// !<tag:example.com,2000:x>. YAML output keeps them and JSON drops them.

// hideTag is reserved so that it can get a meaning later without changing the output
// of files that already use it.
const hideTag = "!hide"

// coreTags are the tags go-yaml processes. It treats any other !! tag as unknown.
var coreTags = map[string]bool{
	tagNull: true, tagBool: true, tagInt: true, tagFloat: true, tagTime: true,
	tagString: true, tagBinary: true, tagMerge: true, tagMap: true, tagSeq: true,
}

// customTag returns the custom tag of n, or "" if n has none. The bare "!" is not a
// custom tag: it only says that the value is a plain string, map, or list.
func customTag(n *yaml.Node) string {
	if n.Kind == yaml.AliasNode {
		return "" // the tag belongs to the node the alias points to
	}
	if tag := n.ShortTag(); !coreTags[tag] {
		return tag
	}
	return ""
}

// tagOrigins holds what a node cannot say itself about where it came from.
type tagOrigins struct {
	// files has the file each node was written in. A node has only a line number,
	// and by the time output is written its file has been merged with others.
	files map[*yaml.Node]string
	// merged has the values of << in a map that have a custom tag or are an alias of a map
	// with one. Their entries are in the resolved map, but the tag has no place there.
	merged map[*yaml.Node][]*yaml.Node
	// order is the document order of each node in preserve mode. Later documents
	// have a higher order, which is how a later << is told from an earlier key.
	order map[*yaml.Node]int
	seq   int
	// writers has the key node that last wrote each explicit key of a merged map.
	writers map[*yaml.Node]map[any]keyWriter
	// merges has each << contributed to a merged map, in the order the files arrived.
	merges map[*yaml.Node][]mergeContrib
	// ready is set once a map's own keys and << have been recorded.
	ready map[*yaml.Node]bool
	// folders has the pack-relative path of the folder that claimed each key of a map.
	folders map[*yaml.Node]map[any]string
}

func newTagOrigins() *tagOrigins {
	return &tagOrigins{
		files:   map[*yaml.Node]string{},
		merged:  map[*yaml.Node][]*yaml.Node{},
		order:   map[*yaml.Node]int{},
		writers: map[*yaml.Node]map[any]keyWriter{},
		merges:  map[*yaml.Node][]mergeContrib{},
		ready:   map[*yaml.Node]bool{},
		folders: map[*yaml.Node]map[any]string{},
	}
}

// copy records that to was made from from. Safe to call on nil receiver.
func (o *tagOrigins) copy(to, from *yaml.Node) {
	if o == nil {
		return
	}
	if file, ok := o.files[from]; ok {
		o.files[to] = file
	}
}

// addMerged records that the tags of sources were lost when they were merged into n.
// Safe to call on nil receiver.
func (o *tagOrigins) addMerged(n *yaml.Node, sources []*yaml.Node) {
	if o != nil && len(sources) > 0 {
		o.merged[n] = append(o.merged[n], sources...)
	}
}

// origins returns the tag origins, or nil if there are none. Safe to call on nil receiver.
func (o *Options) origins() *tagOrigins {
	if o == nil {
		return nil
	}
	return o.tagOrigins
}

// ReservedTagError reports a use of a tag that fyaml reserves. The message says where the
// tag is and why it fails, so callers show it without the context they add to other errors.
type ReservedTagError struct{ tag, at string }

func (e *ReservedTagError) Error() string {
	return fmt.Sprintf("%s at %s: this tag is reserved for a future version of fyaml", e.tag, e.at)
}

// recordTags notes that the nodes in n were written in file, a path relative to the
// pack directory. It fails if one of them is a reserved tag.
func recordTags(n *yaml.Node, file string, opts *Options) error {
	if n == nil {
		return nil
	}
	tag := customTag(n)
	if tag == hideTag {
		return &ReservedTagError{tag: tag, at: nodeAt(file, n)}
	}
	if origins := opts.origins(); origins != nil {
		origins.files[n] = file
	}
	for _, child := range n.Content {
		if err := recordTags(child, file, opts); err != nil {
			return err
		}
	}
	return nil
}

// mergeTag gives dst the custom tag of src, if src has one, when src is merged into it.
func mergeTag(dst, src *yaml.Node, opts *Options) {
	origins := opts.origins()
	if origins != nil {
		origins.addMerged(dst, origins.merged[src])
	}
	if customTag(src) == "" {
		return
	}
	warnReplacedTag(dst, src, opts)
	dst.Tag, dst.Line, dst.Column = src.Tag, src.Line, src.Column
	origins.copy(dst, src)
}

// displayTag is the tag as a warning writes it. A tag that does not start with !
// is shown in the !<...> form.
func displayTag(tag string) string {
	if tag != "" && !strings.HasPrefix(tag, "!") {
		return "!<" + tag + ">"
	}
	return tag
}

// warnReplacedTag logs when two different custom tags meet on a merged map or key.
// The later tag wins, as before. Core tags, a missing tag, and the same tag on
// both sides are not a clash.
func warnReplacedTag(dst, src *yaml.Node, opts *Options) {
	dstTag, srcTag := customTag(dst), customTag(src)
	if dstTag == "" || srcTag == "" || dstTag == srcTag {
		return
	}
	origins := opts.origins()
	dstFile, srcFile := "", ""
	if origins != nil {
		dstFile = origins.files[dst]
		srcFile = origins.files[src]
	}
	opts.log().Warnf("tag %s at %s is replaced by %s at %s",
		displayTag(dstTag), nodeAt(dstFile, dst),
		displayTag(srcTag), nodeAt(srcFile, src))
}

// warnDroppedTags logs each custom tag that is lost when a resolved tree is written: the
// tags of merge sources, and in JSON all others too. A tag reached through several
// aliases or includes is reported once, at the place it is written. For a merge of an
// alias, that is the place of the alias, because YAML keeps the tag at the anchor.
func warnDroppedTags(n *yaml.Node, opts *Options, json bool) {
	origins := opts.origins()
	if origins == nil {
		origins = &tagOrigins{}
	}
	seen := map[string]bool{}
	warn := func(n *yaml.Node, reason string) {
		tag := customTag(n)
		if n.Kind == yaml.AliasNode {
			tag = customTag(n.Alias)
		}
		tag = displayTag(tag)
		if at := nodeAt(origins.files[n], n); !seen[at] {
			seen[at] = true
			opts.log().Warnf("%s at %s was dropped because %s", tag, at, reason)
		}
	}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if json && customTag(n) != "" {
			warn(n, "JSON has no tags")
		}
		for _, source := range origins.merged[n] {
			warn(source, "<< copies only the entries of a map")
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(n)
}
