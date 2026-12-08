// Package yamldirective lets fyaml accept %YAML directives go-yaml rejects.
// go-yaml allows only %YAML 1.1 ("found incompatible YAML document") and has
// no setting to relax that. Parsing is unchanged until that error appears.
// The reported line is then checked with a regex and, when it is a directive
// this package can accept, blanked so a retry sees the same line numbers.
package yamldirective

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/jksmth/fyaml/internal/logger"
	"go.yaml.in/yaml/v4"
)

const incompatibleMsg = "found incompatible YAML document"

// directiveLine matches one source line go-yaml would accept as %YAML major.minor.
// The version components are at most two digits, matching go-yaml's scanner.
var directiveLine = regexp.MustCompile("^(?:\uFEFF)?%YAML[ \t]+([0-9]{1,2}\\.[0-9]{1,2})[ \t]*(?:#.*)?$")

// VersionError is a %YAML major version other than 1.
type VersionError struct {
	File    string
	Line    int
	Column  int
	Version string
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("YAML/JSON syntax error in %s:%d:%d: unsupported %%YAML %s; fyaml only parses YAML 1.x",
		e.File, e.Line, e.Column, e.Version)
}

// Accept calls parse with data. A successful parse is one call.
//
// When parse fails with go-yaml's incompatible-document error and that source
// line is a %YAML directive, %YAML 1.2 and %YAML 1.N (N > 2) are replaced with
// an empty line and parse is retried. The line break stays, so later errors
// keep their line numbers. A major version other than 1 is returned as a
// *VersionError. Any other error, including a line that is not a directive,
// is returned unchanged. Retries stop after one attempt per source line.
func Accept(data []byte, filename string, log logger.Logger, parse func([]byte) error) error {
	// One attempt per byte is enough: each rewrite deletes a directive.
	return accept(data, filename, log, parse, len(data)+1)
}

func accept(data []byte, filename string, log logger.Logger, parse func([]byte) error, limit int) error {
	if log == nil {
		log = logger.Nop()
	}
	if limit < 1 {
		limit = 1
	}
	buf := data
	var err error
	for range limit {
		err = parse(buf)
		if err == nil {
			return nil
		}
		next, retry, adj := blankOne(buf, filename, log, err)
		if adj != nil {
			return adj
		}
		if !retry {
			return err
		}
		buf = next
	}
	return err
}

// blankOne blanks the directive line named by err.
// retry is false when err should be returned as-is.
func blankOne(data []byte, filename string, log logger.Logger, err error) (next []byte, retry bool, adj error) {
	line, col, ok := incompatibleLine(err)
	if !ok {
		return nil, false, nil
	}
	start, brk, end, ok := lineExtent(data, line)
	if !ok {
		return nil, false, nil
	}
	m := directiveLine.FindSubmatch(data[start:brk])
	if m == nil {
		return nil, false, nil
	}
	version := string(m[1])
	majorText, minorText, _ := strings.Cut(version, ".")
	major, _ := strconv.Atoi(majorText)
	minor, _ := strconv.Atoi(minorText)
	if major != 1 {
		if col < 1 {
			col = 1
		}
		return nil, false, &VersionError{File: filename, Line: line, Column: col, Version: version}
	}
	// 1.0 and 1.1 are go-yaml's own result. 1.1 already parses.
	if minor < 2 {
		return nil, false, nil
	}
	next = make([]byte, 0, len(data)-(brk-start))
	next = append(next, data[:start]...)
	next = append(next, data[brk:end]...)
	next = append(next, data[end:]...)
	if minor == 2 {
		log.Debugf("%s declares %%YAML %s; parsing as YAML 1.2", filename, version)
	} else {
		log.Warnf("%s declares %%YAML %s; fyaml parses it as YAML 1.2", filename, version)
		log.Debugf("%s declares %%YAML %s; parsing as YAML 1.2", filename, version)
	}
	return next, true, nil
}

func incompatibleLine(err error) (line, col int, ok bool) {
	var many *yaml.LoadErrors
	if errors.As(err, &many) {
		for _, e := range many.Errors {
			if e != nil && e.Message == incompatibleMsg && e.Mark.Line > 0 {
				return e.Mark.Line, e.Mark.Column, true
			}
		}
	}
	var one *yaml.LoadError
	if errors.As(err, &one) && one.Message == incompatibleMsg && one.Mark.Line > 0 {
		return one.Mark.Line, one.Mark.Column, true
	}
	return 0, 0, false
}

// lineExtent returns the content and break of 1-based line n.
// The break is [brk, end). A last line with no break has brk == end.
func lineExtent(data []byte, n int) (start, brk, end int, ok bool) {
	line := 1
	for i := 0; i < len(data); i++ {
		if data[i] != '\n' && data[i] != '\r' {
			continue
		}
		end = i + 1
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			end = i + 2
		}
		if line == n {
			return start, i, end, true
		}
		line++
		start = end
		i = end - 1
	}
	if line == n {
		return start, len(data), len(data), true
	}
	return 0, 0, 0, false
}
