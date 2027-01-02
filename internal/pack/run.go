package pack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/logger"
)

// Request is a validated pack request. The root package fills defaults first.
type Request struct {
	Dir                    string
	Format                 string
	Mode                   string
	Merge                  string
	Includes               bool
	YAMLVersion            string
	Anchors                string
	NormalizeValues        bool
	FollowExternalSymlinks bool
	Indent                 int
	IndentLists            string
	Quote                  string
	LineWidth              int
	Chroot                 string
	Logger                 logger.Logger
}

// Run packs a directory. Options must already have defaults and validation applied.
func Run(ctx context.Context, opts Request) ([]byte, error) {
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve directory path: %w", err)
	}
	chroot := absDir
	if opts.Chroot != "" {
		absChroot, err := filepath.Abs(opts.Chroot)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve chroot path: %w", err)
		}
		chroot = absChroot
	}
	tree, err := NewTree(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("failed to build filetree: %w", err)
	}
	if tree == nil {
		return handleEmptyOutput(opts.Dir, opts.Format, log)
	}
	mode := ModeCanonical
	if opts.Mode == "preserve" {
		mode = ModePreserve
	}
	mergeStrategy := MergeShallow
	if opts.Merge == "deep" {
		mergeStrategy = MergeDeep
	}
	procOpts := &Options{
		EnableIncludes:         opts.Includes,
		Chroot:                 chroot,
		PackDir:                absDir,
		YAMLVersion:            opts.YAMLVersion,
		NormalizeValues:        opts.NormalizeValues,
		Mode:                   mode,
		MergeStrategy:          mergeStrategy,
		Anchors:                opts.Anchors,
		FollowExternalSymlinks: opts.FollowExternalSymlinks,
		Indent:                 opts.Indent,
		IndentLists:            opts.IndentLists,
		QuotePreference:        opts.Quote,
		LineWidth:              opts.LineWidth,
		JSON:                   opts.Format == "json",
		Logger:                 log,
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context canceled: %w", err)
	}
	node, err := tree.Marshal(procOpts)
	if err != nil {
		var reserved *ReservedTagError
		if errors.As(err, &reserved) {
			return nil, reserved
		}
		var mergeConflict *PreserveMergeError
		if errors.As(err, &mergeConflict) {
			return nil, mergeConflict
		}
		var folderClash *FolderKeyError
		if errors.As(err, &folderClash) {
			return nil, folderClash
		}
		return nil, fmt.Errorf("failed to marshal tree: %w", err)
	}
	result, err := marshalToFormat(node, opts.Format, procOpts)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(result)) == "null" {
		return handleEmptyOutput(opts.Dir, opts.Format, log)
	}
	if opts.Mode == "preserve" && opts.Format == "yaml" {
		if err := validateYAML(result, log); err != nil {
			baseErr := fmt.Errorf("output YAML is invalid: %w\n"+
				"Enable --verbose flag to see the invalid YAML content", err)
			if opts.Anchors == "file" || opts.Anchors == "folder" || opts.Anchors == "global" {
				return nil, fmt.Errorf("%w\n"+
					"In preserve mode with --anchors file, folder, or global, anchor definitions must appear before their aliases.\n"+
					"Consider reorganizing files or using --mode canonical", baseErr)
			}
			return nil, baseErr
		}
		if dup := duplicateAnchorLocs(node, procOpts); dup != "" {
			if err := checkPreserveReadsBack(ctx, opts, result, dup); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func checkPreserveReadsBack(ctx context.Context, opts Request, preserve []byte, dup string) error {
	if len(bytes.TrimSpace(preserve)) == 0 {
		return nil
	}
	var preserved any
	if err := yaml.Unmarshal(preserve, &preserved); err != nil {
		return nil
	}
	canonOpts := opts
	canonOpts.Mode = "canonical"
	canonOpts.Format = "yaml"
	canonOpts.Logger = logger.Nop()
	canonical, err := Run(ctx, canonOpts)
	if err != nil {
		return err
	}
	var canon any
	if err := yaml.Unmarshal(canonical, &canon); err != nil {
		return err
	}
	if !yamlValuesEqual(preserved, canon) {
		return fmt.Errorf("preserve output defines anchor %s more than once and would read back differently; use --mode canonical or unique anchor names", dup)
	}
	return nil
}

func duplicateAnchorLocs(n *yaml.Node, opts *Options) string {
	seen := map[string]*yaml.Node{}
	var found string
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil || found != "" {
			return
		}
		if n.Anchor != "" {
			if prev, ok := seen[n.Anchor]; ok {
				found = fmt.Sprintf("%q at %s and %s", n.Anchor, PackedAnchorLoc(prev, opts), PackedAnchorLoc(n, opts))
				return
			}
			seen[n.Anchor] = n
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(n)
	return found
}

func yamlValuesEqual(a, b any) bool {
	return fmt.Sprintf("%#v", normalizeYAMLValue(a)) == fmt.Sprintf("%#v", normalizeYAMLValue(b))
}

func normalizeYAMLValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeYAMLValue(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalizeYAMLValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeYAMLValue(val)
		}
		return out
	default:
		return v
	}
}

func handleEmptyOutput(dir string, format string, log logger.Logger) ([]byte, error) {
	log.Warnf("no YAML/JSON files found in directory: %s", dir)
	if format == "json" {
		return []byte("null\n"), nil
	}
	return []byte{}, nil
}

func marshalToFormat(node *yaml.Node, format string, styleOpts *Options) ([]byte, error) {
	switch format {
	case "json":
		return EncodeJSON(node, styleOpts)
	case "yaml":
		return EncodeYAML(node, styleOpts)
	default:
		return nil, fmt.Errorf("invalid format: %s", format)
	}
}

func validateYAML(yamlBytes []byte, log logger.Logger) error {
	if err := CheckPackedYAML(yamlBytes); err != nil {
		if log != nil {
			log.Debugf("Invalid YAML content:\n%s", string(yamlBytes))
		}
		return err
	}
	return nil
}
