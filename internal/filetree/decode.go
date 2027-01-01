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
// is applied to each document. Empty means YAMLVersion auto. Includes and
// anchor collection are left to Pack. Reserved tags such as !hide fail here.
func DecodeDocuments(data []byte, filename, yamlVersion string, log logger.Logger) ([]*yaml.Node, error) {
	if log == nil {
		log = logger.Nop()
	}
	opts := &Options{YAMLVersion: yamlVersion, Logger: log}
	return decodeYAMLBytes(data, filename, filename, opts, nil, log, true, true)
}

// decodeYAMLBytes loads every document in data. Pack and unpack share this path.
func decodeYAMLBytes(data []byte, filename, rel string, opts *Options, loaderOpts []yaml.Option, log logger.Logger, warn, debugYAML11 bool) ([]*yaml.Node, error) {
	data = normalizeNewlines(data)
	versions := documentVersions(data)
	var documents []*yaml.Node
	err := yamldirective.Accept(data, filename, log, func(buf []byte) error {
		documents = documents[:0]
		loader, err := yaml.NewLoader(bytes.NewReader(buf), loaderOpts...)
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
			// Skip documents with no content. A null scalar still has content
			// and is rejected later as a non-map.
			if len(doc.Content) == 0 {
				continue
			}
			content := doc.Content[0]
			if opts != nil && opts.anchorDocs != nil {
				opts.anchorDocs[content] = docIndex - 1
			}
			applyYAMLVersion(content, rel, ver, opts, warn)
			if debugYAML11 && opts != nil && opts.honorYAML11(ver) {
				opts.log().Debugf("%s document %d read as YAML 1.1", filename, docIndex)
			}
			documents = append(documents, content)
		}
	})
	if err != nil {
		return nil, formatYAMLError(err, filename, rel)
	}
	for _, doc := range documents {
		if err := recordTags(doc, rel, opts); err != nil {
			return nil, err
		}
	}
	return documents, nil
}
