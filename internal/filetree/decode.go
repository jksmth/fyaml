package filetree

import (
	"bytes"
	"io"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/yamldirective"
)

// DecodeDocuments parses YAML bytes the way Pack reads a file.
// A %YAML 1.x directive that go-yaml rejects is accepted, and YAMLVersion
// is applied to each document. Empty means YAMLVersion auto.
func DecodeDocuments(data []byte, filename, yamlVersion string, log logger.Logger) ([]*yaml.Node, error) {
	if log == nil {
		log = logger.Nop()
	}
	opts := &Options{YAMLVersion: yamlVersion, Logger: log}
	versions := documentVersions(data)
	var documents []*yaml.Node
	err := yamldirective.Accept(data, filename, log, func(buf []byte) error {
		documents = documents[:0]
		loader, err := yaml.NewLoader(bytes.NewReader(buf))
		if err != nil {
			return err
		}
		docIndex := 0
		for {
			var doc yaml.Node
			if err := loader.Load(&doc); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			ver := documentVersion(versions, docIndex)
			docIndex++
			if len(doc.Content) == 0 {
				continue
			}
			content := doc.Content[0]
			applyYAMLVersion(content, filename, ver, opts, true)
			documents = append(documents, content)
		}
	})
	if err != nil {
		return nil, formatYAMLError(err, filename, filename)
	}
	return documents, nil
}
