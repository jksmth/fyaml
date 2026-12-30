// Package yamldirective accepts %YAML 1.x directives that go-yaml rejects.
package yamldirective

import (
	"errors"
	"regexp"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

const incompatibleMsg = "found incompatible YAML document"

// directiveLine matches a %YAML 1.x directive. Version digits match go-yaml (at most two).
var directiveLine = regexp.MustCompile("^(?:\uFEFF)?%YAML[ \t]+(1\\.[0-9]{1,2})[ \t]*(?:#.*)?$")

// Accept calls parse. A %YAML 1.x line go-yaml rejects is blanked (the line
// break stays) and parse is retried. A debug line names the file and version.
// Any other error is returned unchanged.
func Accept(data []byte, filename string, log logger.Logger, parse func([]byte) error) error {
	if log == nil {
		log = logger.Nop()
	}
	buf := data
	var err error
	for range len(data) + 1 {
		if err = parse(buf); err == nil {
			return nil
		}
		start, brk, _, ok := lineExtent(buf, incompatibleLine(err))
		if !ok {
			return err
		}
		m := directiveLine.FindSubmatch(buf[start:brk])
		if m == nil {
			return err
		}
		log.Debugf("%s declares %%YAML %s; parsing as YAML 1.2", filename, string(m[1]))
		buf = append(append([]byte{}, buf[:start]...), buf[brk:]...)
	}
	return err
}

func incompatibleLine(err error) int {
	var many *yaml.LoadErrors
	if errors.As(err, &many) {
		for _, e := range many.Errors {
			if e != nil && e.Message == incompatibleMsg && e.Mark.Line > 0 {
				return e.Mark.Line
			}
		}
	}
	var one *yaml.LoadError
	if errors.As(err, &one) && one.Message == incompatibleMsg && one.Mark.Line > 0 {
		return one.Mark.Line
	}
	return 0
}

// lineExtent returns line n (1-based). The line break is [brk, end).
func lineExtent(data []byte, n int) (start, brk, end int, ok bool) {
	if n < 1 {
		return 0, 0, 0, false
	}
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
