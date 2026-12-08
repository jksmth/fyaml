// Package filetree provides filesystem traversal for FYAML packing.
package filetree

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/jksmth/fyaml/internal/include"
	"github.com/jksmth/fyaml/internal/yamldirective"
	"go.yaml.in/yaml/v4"
)

// parseYAMLFile reads and parses a YAML file, applying includes and boolean conversion.
// For multi-document files, all documents are merged into a single result.
// Returns the root yaml.Node, or nil if the file is empty/not YAML.
func (n *Node) parseYAMLFile(opts *Options) (*yaml.Node, error) {
	if n.Info.IsDir() || !isYaml(n.Info) {
		return nil, nil
	}

	opts.log().Debugf("Processing: %s", n.FullPath)

	documents, err := n.decodeYAMLDocuments(opts)
	if err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}

	documents, err = n.processIncludesForDocuments(documents, opts)
	if err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}

	root, err := n.mergeDocuments(documents, opts)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, nil
	}

	// Convert YAML 1.1 booleans if enabled
	if opts != nil && opts.ConvertBooleans {
		normalizeYAML11Booleans(root)
	}

	return root, nil
}

// prepareYAMLBuffer reads the file bytes to parse.
// Cross-file anchors are supplied by the alias-data plugin.
func (n *Node) prepareYAMLBuffer(opts *Options) ([]byte, error) {
	return n.readPackFile(opts)
}

// decodeYAMLDocuments reads and decodes all YAML documents from the file.
// Returns a slice of document content nodes (one per document).
func (n *Node) decodeYAMLDocuments(opts *Options) ([]*yaml.Node, error) {
	buf, err := n.prepareYAMLBuffer(opts)
	if err != nil {
		return nil, err
	}

	// With anchors enabled, one plugin resolves aliases against earlier anchors
	// in this document, earlier documents in this file, then the tree registry.
	// With anchors disabled, the hint policy keeps that document scope and, on
	// an unknown alias, reports when another file defines the name.
	loaderOpts := []yaml.Option{}
	if opts != nil && opts.EnableAnchors {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(anchorPlugin(opts)))
	} else if plugin := anchorHintPlugin(opts, n); plugin != nil {
		loaderOpts = append(loaderOpts, yaml.WithPlugin(plugin))
	}

	// A %YAML 1.x line go-yaml rejects is blanked and the parse is retried.
	var documents []*yaml.Node
	err = yamldirective.Accept(buf, n.FullPath, opts.log(), func(data []byte) error {
		documents = documents[:0]
		loader, err := yaml.NewLoader(bytes.NewReader(data), loaderOpts...)
		if err != nil {
			return err
		}
		for {
			var doc yaml.Node
			if err := loader.Load(&doc); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			// Skip documents with no content. A null scalar (an explicit empty
			// document, for example) still has content and is rejected later as a non-map.
			if len(doc.Content) == 0 {
				continue
			}
			// Keep all user documents (supports multi-document files).
			// mergeDocuments validates that all documents are mappings.
			documents = append(documents, doc.Content[0])
		}
	})
	if err != nil {
		return nil, formatYAMLError(err, n.FullPath)
	}
	return documents, nil
}

// processIncludesForDocuments processes includes for each document.
// Returns a new slice with only non-empty documents after processing.
func (n *Node) processIncludesForDocuments(documents []*yaml.Node, opts *Options) ([]*yaml.Node, error) {
	if opts == nil || !opts.EnableIncludes {
		if opts != nil {
			rel := n.packRelPath(opts)
			for _, doc := range documents {
				warnDisabledIncludes(doc, rel, opts)
			}
		}
		return documents, nil
	}

	baseDir := filepath.Dir(n.FullPath)
	var validDocuments []*yaml.Node

	for i, docNode := range documents {
		// Wrap in a document node for ProcessIncludes
		doc := &yaml.Node{
			Kind:    yaml.DocumentNode,
			Content: []*yaml.Node{docNode},
		}
		relBase := opts.Chroot
		if opts.PackDir != "" {
			relBase = opts.PackDir
		}
		// The file being packed starts the include chain, so a self-include
		// is caught on the first hop instead of recursing.
		// Included fragments use the same anchor plugin as packed files, so an
		// alias in a file reached only via !include resolves against the tree
		// anchor table when anchors are enabled (#135).
		var loadOpts []yaml.Option
		if opts.EnableAnchors {
			loadOpts = append(loadOpts, yaml.WithPlugin(anchorPlugin(opts)))
		}
		if err := include.ProcessIncludesInFileWithOptions(doc, n.FullPath, baseDir, opts.Chroot, relBase, loadOpts...); err != nil {
			return nil, fmt.Errorf("failed to process includes in document %d of %s: %w", i+1, n.FullPath, err)
		}
		if len(doc.Content) == 0 {
			// Document became empty after includes, skip it
			continue
		}
		validDocuments = append(validDocuments, doc.Content[0])
	}

	return validDocuments, nil
}

// mergeDocuments merges multiple documents into a single node.
// Returns the merged node, or the single document if only one exists.
// Returns an error if any document is not a map.
func (n *Node) mergeDocuments(documents []*yaml.Node, opts *Options) (*yaml.Node, error) {
	if len(documents) == 0 {
		return nil, nil
	}

	// Get merge strategy from options (default to shallow)
	strategy := MergeShallow
	if opts != nil && opts.MergeStrategy == MergeDeep {
		strategy = MergeDeep
	}

	// Validate and merge all documents in a single loop
	merged := documents[0]
	for i, doc := range documents {
		if doc.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("expected map for document %d, got %v in %s", i+1, doc.Kind, n.FullPath)
		}
		if i > 0 {
			mergeMapping(merged, doc, strategy)
		}
	}

	return merged, nil
}

// normalizeYAML11Booleans converts unquoted YAML 1.1 boolean strings to
// canonical true/false. Only mapping values and sequence items are converted.
// Mapping keys are left unchanged, so keys such as "on" and "yes" do not
// collide. Quoted strings are left unchanged.
//
// y/Y/n/N are not converted. YAML 1.1 lists them, but SnakeYAML (what
// CircleCI's compiler parses with) does not treat them as booleans.
func normalizeYAML11Booleans(n *yaml.Node) {
	normalizeYAML11BooleanNode(n, false)
}

// normalizeYAML11BooleanNode walks n. isKey is true when n is a mapping key.
func normalizeYAML11BooleanNode(n *yaml.Node, isKey bool) {
	if n == nil {
		return
	}

	if n.Kind == yaml.ScalarNode {
		// Only normalize unquoted scalar values that aren't already booleans.
		if !isKey && n.Style == 0 && n.ShortTag() != "!!bool" {
			switch n.Value {
			case "yes", "Yes", "YES", "on", "On", "ON":
				n.Value = "true"
				n.Tag = "!!bool"
			case "no", "No", "NO", "off", "Off", "OFF":
				n.Value = "false"
				n.Tag = "!!bool"
			}
		}
		return
	}

	// Mappings alternate key, value, key, value through Content.
	if n.Kind == yaml.MappingNode {
		for i, child := range n.Content {
			normalizeYAML11BooleanNode(child, i%2 == 0)
		}
		return
	}

	for _, child := range n.Content {
		normalizeYAML11BooleanNode(child, false)
	}
}

// formatYAMLError formats a yaml error with position information if available.
func formatYAMLError(err error, filePath string) error {
	if err == nil {
		return nil
	}

	// LoadErrors first: LoadErrors.As can match *ConstructError, so *LoadErrors
	// would otherwise be handled as a single LoadError.
	var loadErrors *yaml.LoadErrors
	if errors.As(err, &loadErrors) {
		var errMsgs []string
		for _, e := range loadErrors.Errors {
			if e.Mark.Line > 0 || e.Mark.Column > 0 {
				errMsgs = append(errMsgs, fmt.Sprintf("  line %d:%d: %v",
					e.Mark.Line, e.Mark.Column, e.Message))
			} else {
				errMsgs = append(errMsgs, fmt.Sprintf("  %v", e.Message))
			}
		}
		return fmt.Errorf("YAML/JSON type errors in %s:\n%s",
			filePath, strings.Join(errMsgs, "\n"))
	}

	// LoadError: single syntax/construct error with position
	var loadErr *yaml.LoadError
	if errors.As(err, &loadErr) {
		return fmt.Errorf("YAML/JSON syntax error in %s:%d:%d: %s",
			filePath, loadErr.Mark.Line, loadErr.Mark.Column, loadErr.Message)
	}

	// Fallback to generic error with file path
	return fmt.Errorf("failed to parse YAML/JSON in %s: %w", filePath, err)
}
