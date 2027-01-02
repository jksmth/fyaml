package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"
)

// configCandidates are the config file names, first match wins.
// More than one match in the same search is an error.
var configCandidates = []string{
	".fyaml.yml",
	".fyaml.yaml",
	"fyaml.yml",
	"fyaml.yaml",
	filepath.Join(".config", "fyaml.yml"),
	filepath.Join(".config", "fyaml.yaml"),
}

// configAnchors reads the anchors key from a discovered config file.
// Other keys are left for the later config-file work; this option follows
// the same file names and the anchors key from the flags convention.
func configAnchors() (string, error) {
	path, err := discoverConfig()
	if err != nil || path == "" {
		return "", err
	}
	// #nosec G304 -- path is one of the fixed config candidate names in the working directory
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read config file %s: %w", path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("invalid config file %s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return "", nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return "", fmt.Errorf("invalid config file %s: expected a map", path)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		val := root.Content[i+1]
		if key.Value != "anchors" {
			continue
		}
		if val.Kind != yaml.ScalarNode {
			return "", fmt.Errorf("invalid anchors in %s: %q (must be 'document', 'folder', or 'global')", path, val.Value)
		}
		return val.Value, nil
	}
	return "", nil
}

func discoverConfig() (string, error) {
	var found []string
	for _, name := range configCandidates {
		if _, err := os.Stat(name); err == nil {
			found = append(found, name)
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("multiple config files found: %v", found)
	}
}
