package pack

import "github.com/jksmth/fyaml/v2/internal/filetree"

type Options = filetree.Options
type Mode = filetree.Mode
type MergeStrategy = filetree.MergeStrategy

const (
	ModeCanonical = filetree.ModeCanonical
	ModePreserve  = filetree.ModePreserve
	MergeShallow  = filetree.MergeShallow
	MergeDeep     = filetree.MergeDeep
)
