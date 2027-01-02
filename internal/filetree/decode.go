package filetree

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/jksmth/fyaml/v2/internal/logger"
	"github.com/jksmth/fyaml/v2/internal/yamldirective"
	"go.yaml.in/yaml/v4"
	"io"
	"strings"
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
	return DecodeYAMLBytes(data, filename, filename, opts, nil, log, true, true)
}

// decodeYAMLBytes loads every document in data. Pack and unpack share this path.
func DecodeYAMLBytes(data []byte, filename, rel string, opts *Options, loaderOpts []yaml.Option, log logger.Logger, warn, debugYAML11 bool) ([]*yaml.Node, error) {
	data = normalizeNewlines(data)
	versions := DocumentVersions(data)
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
			ver := DocumentVersion(versions, docIndex)
			docIndex++
			// Skip documents with no content. A null scalar still has content
			// and is rejected later as a non-map.
			if len(doc.Content) == 0 {
				continue
			}
			content := doc.Content[0]
			if opts != nil && opts.AnchorDocs != nil {
				opts.AnchorDocs[content] = docIndex - 1
			}
			ApplyYAMLVersion(content, rel, ver, opts, warn)
			if debugYAML11 && opts != nil && opts.HonorYAML11(ver) {
				opts.Log().Debugf("%s document %d read as YAML 1.1", filename, docIndex)
			}
			documents = append(documents, content)
		}
	})
	if err != nil {
		return nil, formatYAMLError(err, filename, rel)
	}
	for _, doc := range documents {
		if err := RecordTags(doc, rel, opts); err != nil {
			return nil, err
		}
	}
	return documents, nil
}

// yaml11Bool reports whether s is a boolean that only YAML 1.1 recognizes, and its value.
func yaml11Bool(s string) (value, ok bool) {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON":
		return true, true
	case "n", "N", "no", "No", "NO", "off", "Off", "OFF":
		return false, true
	}
	return false, false
}

// formatYAMLError formats a yaml error with position information if available.
// Unknown-anchor errors are not syntax errors: they keep a located
// `unknown anchor "name"` message and drop the YAML/JSON syntax prefix.
func formatYAMLError(err error, filePath, anchorPath string) error {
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
		loc := anchorPath
		if loc == "" {
			loc = filePath
		}
		if msg, ok := formatAmbiguousAnchor(loadErr.Message, loc, loadErr.Mark.Line, loadErr.Mark.Column); ok {
			return errors.New(msg)
		}
		if msg, ok := formatUnknownAnchor(loadErr.Message, loc, loadErr.Mark.Line, loadErr.Mark.Column); ok {
			return errors.New(msg)
		}
		return fmt.Errorf("YAML/JSON syntax error in %s:%d:%d: %s",
			filePath, loadErr.Mark.Line, loadErr.Mark.Column, loadErr.Message)
	}

	// Fallback to generic error with file path
	return fmt.Errorf("failed to parse YAML/JSON in %s: %w", filePath, err)
}

// formatUnknownAnchor rewrites an unknown-anchor message to double quotes and
// a file:line:col location. ok is false when msg is not an unknown-anchor error.
func formatUnknownAnchor(msg, file string, line, col int) (string, bool) {
	name, tail, ok := splitUnknownAnchor(msg)
	if !ok {
		return "", false
	}
	if strings.HasPrefix(tail, " in ") {
		body := strings.TrimPrefix(tail, " in ")
		named, reason, found := strings.Cut(body, ": ")
		if !found {
			named, reason = body, ""
		}
		return unknownAnchorText(name, named, line, col, reason), true
	}
	return unknownAnchorText(name, file, line, col, strings.TrimSpace(tail)), true
}

func splitUnknownAnchor(msg string) (name, tail string, ok bool) {
	const prefix = "unknown anchor "
	if !strings.HasPrefix(msg, prefix) {
		return "", "", false
	}
	rest := msg[len(prefix):]
	if len(rest) < 2 {
		return "", "", false
	}
	quote := rest[0]
	if quote != '\'' && quote != '"' {
		return "", "", false
	}
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return "", "", false
	}
	return rest[1 : 1+end], rest[2+end:], true
}

func unknownAnchorText(name, file string, line, col int, reason string) string {
	loc := file
	if file != "" && line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", file, line, col)
	}
	if loc == "" {
		if reason == "" {
			return fmt.Sprintf("unknown anchor %q", name)
		}
		return fmt.Sprintf("unknown anchor %q: %s", name, reason)
	}
	if reason == "" {
		return fmt.Sprintf("unknown anchor %q in %s", name, loc)
	}
	return fmt.Sprintf("unknown anchor %q in %s: %s", name, loc, reason)
}

func formatAmbiguousAnchor(msg, file string, line, col int) (string, bool) {
	const prefix = "anchor "
	if !strings.HasPrefix(msg, prefix) || !strings.Contains(msg, " is ambiguous:") {
		return "", false
	}
	rest := msg[len(prefix):]
	if len(rest) < 2 || rest[0] != '"' {
		return "", false
	}
	end := strings.IndexByte(rest[1:], '"')
	if end < 0 {
		return "", false
	}
	name := rest[1 : 1+end]
	tail := rest[2+end:]
	if strings.HasPrefix(tail, " used at ") {
		_, tail, _ = strings.Cut(tail, " is ambiguous:")
		tail = " is ambiguous:" + tail
	}
	loc := file
	if file != "" && line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", file, line, col)
	}
	if loc == "" {
		return fmt.Sprintf("anchor %q%s", name, tail), true
	}
	return fmt.Sprintf("anchor %q used at %s%s", name, loc, tail), true
}

func normalizeNewlines(data []byte) []byte {
	if !bytes.Contains(data, []byte{'\r'}) {
		return data
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(data, []byte{'\r'}, []byte{'\n'})
}
