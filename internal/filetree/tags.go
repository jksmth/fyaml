package filetree

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// tags.go handles custom tags: every tag that YAML does not define itself, such as
// !Ref or !<tag:example.com,2000:x>. YAML output keeps them and JSON drops them.

// hideTag is reserved so that it can get a meaning later without changing the output
// of files that already use it.
const hideTag = "!hide"

// customTag returns the custom tag of n, or "" if n has none. The bare "!" is not a
// custom tag: it only says that the value is a plain string, map, or list.
func customTag(n *yaml.Node) string {
	if n.Kind == yaml.AliasNode {
		return "" // the tag belongs to the node the alias points to
	}
	if tag := n.ShortTag(); !strings.HasPrefix(tag, "!!") {
		return tag
	}
	return ""
}

// tagFiles records the file each custom-tagged node was written in. A node has only a
// line number, and by the time JSON is written its file has been merged with others.
type tagFiles map[*yaml.Node]string

// copy records that to was made from from. Safe to call on a nil map.
func (f tagFiles) copy(to, from *yaml.Node) {
	if file, ok := f[from]; ok {
		f[to] = file
	}
}

// files returns the tag file table, or nil if there is none. Safe to call on nil receiver.
func (o *Options) files() tagFiles {
	if o == nil {
		return nil
	}
	return o.tagFiles
}

// reservedTagError reports a use of a tag that fyaml reserves.
type reservedTagError struct{ tag, at string }

func (e *reservedTagError) Error() string {
	return fmt.Sprintf("%s at %s: this tag is reserved for a future version of fyaml", e.tag, e.at)
}

// recordTags notes that the custom tags in n were written in file, a path relative to
// the pack directory. It fails if one of them is reserved.
func recordTags(n *yaml.Node, file string, opts *Options) error {
	if n == nil {
		return nil
	}
	if tag := customTag(n); tag != "" {
		if tag == hideTag {
			return &reservedTagError{tag: tag, at: nodeAt(file, n)}
		}
		if files := opts.files(); files != nil {
			files[n] = file
		}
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
	if customTag(src) == "" {
		return
	}
	dst.Tag, dst.Line, dst.Column = src.Tag, src.Line, src.Column
	opts.files().copy(dst, src)
}

// warnDroppedTags logs each custom tag in a resolved tree that is about to be written
// as JSON. A tag reached through several aliases or includes is reported once, at the
// place it is written.
func warnDroppedTags(n *yaml.Node, opts *Options) {
	files := opts.files()
	seen := map[string]bool{}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if tag := customTag(n); tag != "" {
			if !strings.HasPrefix(tag, "!") {
				tag = "!<" + tag + ">"
			}
			if at := nodeAt(files[n], n); !seen[at] {
				seen[at] = true
				opts.log().Warnf("%s at %s was dropped because JSON has no tags", tag, at)
			}
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(n)
}
