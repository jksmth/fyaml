package filetree

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// tags.go handles custom tags: every tag that is not a core tag, such as !Ref, !!set or
// !<tag:example.com,2000:x>. YAML output keeps them and JSON drops them.

// hideTag is reserved so that it can get a meaning later without changing the output
// of Files that alReady use it.
const hideTag = "!hide"

// coreTags are the tags go-yaml processes. It treats any other !! tag as unknown.
var coreTags = map[string]bool{
	tagNull: true, tagBool: true, tagInt: true, tagFloat: true, tagTime: true,
	tagString: true, tagBinary: true, TagMerge: true, tagMap: true, TagSeq: true,
}

// customTag returns the custom tag of n, or "" if n has none. The bare "!" is not a
// custom tag: it only says that the value is a plain string, map, or list.
func CustomTag(n *yaml.Node) string {
	if n.Kind == yaml.AliasNode {
		return "" // the tag belongs to the node the alias points to
	}
	if tag := n.ShortTag(); !coreTags[tag] {
		return tag
	}
	return ""
}

// TagOrigins holds what a node cannot say itself about where it came from.
type TagOrigins struct {
	// Files has the file each node was written in. A node has only a line number,
	// and by the time output is written its file has been Merged with others.
	Files map[*yaml.Node]string
	// Merged has the values of << in a map that have a custom tag or are an alias of a map
	// with one. Their entries are in the resolved map, but the tag has no place there.
	Merged map[*yaml.Node][]*yaml.Node
	// Order is the document Order of each node in preserve mode. Later documents
	// have a higher Order, which is how a later << is told from an earlier key.
	Order map[*yaml.Node]int
	Seq   int
	// Writers has the key node that last wrote each explicit key of a Merged map.
	Writers map[*yaml.Node]map[any]KeyWriter
	// Merges has each << contributed to a Merged map, in the Order the Files arrived.
	Merges map[*yaml.Node][]MergeContrib
	// Ready is set once a map's own keys and << have been recorded.
	Ready map[*yaml.Node]bool
	// Folders has the pack-relative path of the folder that claimed each key of a map.
	Folders map[*yaml.Node]map[any]string
}

func NewTagOrigins() *TagOrigins {
	return &TagOrigins{
		Files:   map[*yaml.Node]string{},
		Merged:  map[*yaml.Node][]*yaml.Node{},
		Order:   map[*yaml.Node]int{},
		Writers: map[*yaml.Node]map[any]KeyWriter{},
		Merges:  map[*yaml.Node][]MergeContrib{},
		Ready:   map[*yaml.Node]bool{},
		Folders: map[*yaml.Node]map[any]string{},
	}
}

// copy records that to was made from from. Safe to call on nil receiver.
func (o *TagOrigins) Copy(to, from *yaml.Node) {
	if o == nil {
		return
	}
	if file, ok := o.Files[from]; ok {
		o.Files[to] = file
	}
}

// addMerged records that the tags of sources were lost when they were Merged into n.
// Safe to call on nil receiver.
func (o *TagOrigins) addMerged(n *yaml.Node, sources []*yaml.Node) {
	if o != nil && len(sources) > 0 {
		o.Merged[n] = append(o.Merged[n], sources...)
	}
}

// origins returns the tag origins, or nil if there are none. Safe to call on nil receiver.
func (o *Options) Origins() *TagOrigins {
	if o == nil {
		return nil
	}
	return o.TagOrigins
}

// ReservedTagError reports a use of a tag that fyaml reserves. The message says where the
// tag is and why it fails, so callers show it without the context they add to other errors.
type ReservedTagError struct{ tag, at string }

func (e *ReservedTagError) Error() string {
	return fmt.Sprintf("%s at %s: this tag is reserved for a future version of fyaml", e.tag, e.at)
}

// recordTags notes that the nodes in n were written in file, a path relative to the
// pack directory. It fails if one of them is a reserved tag.
func RecordTags(n *yaml.Node, file string, opts *Options) error {
	if n == nil {
		return nil
	}
	tag := CustomTag(n)
	if tag == hideTag {
		return &ReservedTagError{tag: tag, at: nodeAt(file, n)}
	}
	if origins := opts.Origins(); origins != nil {
		origins.Files[n] = file
	}
	for _, child := range n.Content {
		if err := RecordTags(child, file, opts); err != nil {
			return err
		}
	}
	return nil
}

// mergeTag gives dst the custom tag of src, if src has one, when src is Merged into it.
func MergeTag(dst, src *yaml.Node, opts *Options) {
	origins := opts.Origins()
	if origins != nil {
		origins.addMerged(dst, origins.Merged[src])
	}
	if CustomTag(src) == "" {
		return
	}
	WarnReplacedTag(dst, src, opts)
	dst.Tag, dst.Line, dst.Column = src.Tag, src.Line, src.Column
	origins.Copy(dst, src)
}

// displayTag is the tag as a warning writes it. A tag that does not start with !
// is shown in the !<...> form.
func displayTag(tag string) string {
	if tag != "" && !strings.HasPrefix(tag, "!") {
		return "!<" + tag + ">"
	}
	return tag
}

// warnReplacedTag logs when two different custom tags meet on a Merged map or key.
// The later tag wins, as before. Core tags, a missing tag, and the same tag on
// both sides are not a clash.
func WarnReplacedTag(dst, src *yaml.Node, opts *Options) {
	dstTag, srcTag := CustomTag(dst), CustomTag(src)
	if dstTag == "" || srcTag == "" || dstTag == srcTag {
		return
	}
	origins := opts.Origins()
	dstFile, srcFile := "", ""
	if origins != nil {
		dstFile = origins.Files[dst]
		srcFile = origins.Files[src]
	}
	opts.Log().Warnf("tag %s at %s is replaced by %s at %s",
		displayTag(dstTag), nodeAt(dstFile, dst),
		displayTag(srcTag), nodeAt(srcFile, src))
}

// warnDroppedTags logs each custom tag that is lost when a resolved tree is written: the
// tags of merge sources, and in JSON all others too. A tag reached through several
// aliases or includes is reported once, at the place it is written. For a merge of an
// alias, that is the place of the alias, because YAML keeps the tag at the anchor.
func warnDroppedTags(n *yaml.Node, opts *Options, json bool) {
	origins := opts.Origins()
	if origins == nil {
		origins = &TagOrigins{}
	}
	seen := map[string]bool{}
	warn := func(n *yaml.Node, reason string) {
		tag := CustomTag(n)
		if n.Kind == yaml.AliasNode {
			tag = CustomTag(n.Alias)
		}
		tag = displayTag(tag)
		if at := nodeAt(origins.Files[n], n); !seen[at] {
			seen[at] = true
			opts.Log().Warnf("%s at %s was dropped because %s", tag, at, reason)
		}
	}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if json && CustomTag(n) != "" {
			warn(n, "JSON has no tags")
		}
		for _, source := range origins.Merged[n] {
			warn(source, "<< copies only the entries of a map")
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(n)
}
