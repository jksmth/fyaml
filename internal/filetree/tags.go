package filetree

import (
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
	"strings"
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

func (o *TagOrigins) NextOrder() int {
	if o == nil {
		return 0
	}
	o.Seq++
	return o.Seq
}

func (o *TagOrigins) Stamp(n *yaml.Node, order int) {
	if o == nil || n == nil {
		return
	}
	if o.Order == nil {
		o.Order = map[*yaml.Node]int{}
	}
	o.Order[n] = order
	for _, child := range n.Content {
		o.Stamp(child, order)
	}
}

func (o *TagOrigins) NodeOrder(n *yaml.Node) int {
	if o == nil || n == nil {
		return 0
	}
	return o.Order[n]
}

// Mode controls the marshaling behavior.
type Mode string

const (
	// ModeCanonical produces canonical output with sorted keys and no comments (default).
	ModeCanonical Mode = "canonical"
	// ModePreserve preserves authored key order and comments.
	ModePreserve Mode = "preserve"
)

// MergeStrategy controls how maps are merged when multiple files contribute to the same key.
type MergeStrategy string

const (
	// MergeShallow uses "last wins" behavior - later values completely replace earlier ones (default).
	MergeShallow MergeStrategy = "shallow"
	// MergeDeep recursively merges nested maps, only replacing values at the leaf level.
	MergeDeep MergeStrategy = "deep"
)

// Options controls how the filetree is processed during marshaling.
type Options struct {
	// Include processing
	EnableIncludes bool   // Process !include, !include-text, and <<include(file)>>
	Chroot         string // Absolute path to chroot boundary (confinement boundary)
	PackDir        string // Absolute pack directory; include-cycle paths are relative to it (empty: use Chroot)

	// YAML processing
	YAMLVersion       string              // auto, 1.1, or 1.2. Empty means auto.
	CollectingAnchors bool                // Internal: skip YAML 1.1 warnings while collecting anchors
	YAML11KeyWarns    map[string]struct{} // Internal: YAML 1.1 boolean keys already warned
	Mode              Mode                // Marshaling mode: canonical (default) or preserve
	MergeStrategy     MergeStrategy       // Merge strategy: shallow (default) or deep
	Anchors           string              // document, file, folder, or global. Empty means global.
	AnchorRegistry    any                 // Internal: populated during processing when anchors are shared
	AnchorPlugin      any                 // Internal: Alias-Data plugin, created once per Options
	AnchorHint        any                 // Internal: names the file that defines an unknown alias when anchors are off
	TagOrigins        *TagOrigins         // Internal: where custom tags were written, for warnings
	AnchorDocs        map[*yaml.Node]int  // Internal: loader document index of each collected document

	// FollowExternalSymlinks packs file symlinks that resolve outside the pack
	// directory. Directory symlinks are never followed. Dangling links always error.
	// This does not change !include handling.
	FollowExternalSymlinks bool

	// JSON says the result will be written with EncodeJSON.
	JSON bool

	// NormalizeValues rewrites scalars in canonical YAML from their resolved value
	// instead of keeping them as written. JSON values are always written from the
	// resolved value. JSON keys stay as written unless NormalizeValues is set.
	NormalizeValues bool

	// YAML dump style (used by DumperOptions)
	Indent          int    // Spaces for indentation (0 or negative defaults to 2 in DumperOptions)
	IndentLists     string // "" or "off" = compact sequences (default). "on" = indent under the key
	QuotePreference string // "" or "single" = single quotes (default). "double" or "legacy"
	LineWidth       int    // 0 or negative: no wrapping. >0: wrap plain scalars at N columns

	// Logging
	Logger logger.Logger // Logger for verbose output (nil-safe: defaults to Nop())
}

// noteYAML11KeyWarn records a YAML 1.1 boolean key warning.
// It reports whether this file position and spelling have not been warned yet.
func (o *Options) NoteYAML11KeyWarn(id string) bool {
	if o.YAML11KeyWarns == nil {
		o.YAML11KeyWarns = make(map[string]struct{})
	}
	if _, seen := o.YAML11KeyWarns[id]; seen {
		return false
	}
	o.YAML11KeyWarns[id] = struct{}{}
	return true
}

// log returns the logger, defaulting to Nop() if nil.
func (o *Options) Log() logger.Logger {
	if o == nil || o.Logger == nil {
		return logger.Nop()
	}
	return o.Logger
}

// EffectiveIndent returns the indent value, defaulting to 2 if not set or invalid.
// Safe to call on nil receiver.
func (o *Options) EffectiveIndent() int {
	if o == nil || o.Indent < 1 {
		return 2
	}
	return o.Indent
}

// DumperOptions returns yaml.Option slice for creating a Dumper with these settings.
// Safe to call on nil receiver (returns v2 defaults: indent 2, compact sequences, single quoting, no line wrapping).
func (o *Options) DumperOptions() []yaml.Option {
	opts := []yaml.Option{yaml.WithIndent(o.EffectiveIndent())}
	// go-yaml v4's dumper wraps at 80 columns by default. v3 and v4.0.0-rc.3
	// left plain scalars on one line (emitter best_width -1). 0 and negative
	// widths mean no wrapping. The emitter treats a non-negative width of at
	// most twice the indent, including 0, as 80, so unlimited width is -1.
	// A positive LineWidth is passed through as WithLineWidth(N).
	width := -1
	if o != nil && o.LineWidth > 0 {
		width = o.LineWidth
	}
	opts = append(opts, yaml.WithLineWidth(width))

	// Compact sequences are the default. IndentLists "on" restores indented lists.
	compactSeq := o == nil || o.IndentLists != "on"
	opts = append(opts, yaml.WithCompactSeqIndent(compactSeq))

	quoteStyle := yaml.QuoteSingle
	if o != nil {
		switch o.QuotePreference {
		case "double":
			quoteStyle = yaml.QuoteDouble
		case "legacy":
			quoteStyle = yaml.QuoteLegacy
		case "single", "":
			quoteStyle = yaml.QuoteSingle
		}
	}
	opts = append(opts, yaml.WithQuotePreference(quoteStyle))

	return opts
}

// canonical reports whether canonical mode is selected. Safe to call on nil receiver.
func (o *Options) Canonical() bool {
	return o == nil || o.Mode != ModePreserve
}

// normalizeValues reports whether canonical YAML rewrites scalars. Safe to call on nil receiver.
func (o *Options) NormalizeValuesOn() bool {
	return o != nil && o.NormalizeValues
}

// deepMerge reports whether nested maps are merged. Safe to call on nil receiver.
func (o *Options) DeepMerge() bool {
	return o != nil && o.MergeStrategy == MergeDeep
}

// Marshal merges the tree into one node, or nil if there is no content.
// If opts is nil, processing features are disabled and canonical mode is used.
//
// In preserve mode the node keeps the authored aliases, merge keys, and comments.
// In canonical mode those are resolved; EncodeYAML then sorts the keys.

func (o *Options) AnchorScope() string {
	if o == nil || o.Anchors == "" {
		return "global"
	}
	return o.Anchors
}

func (o *Options) SharedAnchors() bool {
	scope := o.AnchorScope()
	return scope == "file" || scope == "folder" || scope == "global"
}
