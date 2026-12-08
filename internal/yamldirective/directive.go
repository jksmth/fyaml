// Package yamldirective rewrites %YAML version directives before go-yaml parses
// user input. go-yaml rejects every version other than 1.1 ("found incompatible
// YAML document") and has no setting to relax that. fyaml already parses with
// mostly YAML 1.2 rules, so a 1.2 header is accurate and a newer 1.x minor is
// handled the way the YAML spec describes: parse it as the newest minor this
// processor implements, and warn.
package yamldirective

import (
	"fmt"
	"unicode/utf8"

	"github.com/jksmth/fyaml/internal/logger"
)

// Prepare returns the bytes to hand to go-yaml.
//
// A %YAML directive is rewritten only when it is a real directive line in a
// document prelude (before ---). Comments, blank lines, and %TAG lines in that
// prelude are left as written. Each document after ... may have its own
// prelude. %YAML text inside a scalar, block scalar, comment, or later in a
// document body is not a directive and is not changed.
//
//	%YAML 1.1 and %YAML 1.0 stay as written. 1.1 already parses. 1.0 still
//	fails in go-yaml, with the same error as today.
//	%YAML 1.2 becomes an empty line, so later error positions stay aligned
//	with the source. A debug line names the file.
//	%YAML 1.N with N > 2 is replaced the same way, and a warning is logged.
//	The pack still succeeds.
//	A major version other than 1 is an error naming the file and the version.
//	A second %YAML directive in the same prelude is left untouched, so go-yaml
//	still reports the duplicate.
//
// Line breaks, including CRLF, stay in place. A leading UTF-8 BOM is preserved.
// An empty buffer is returned unchanged. A nil logger drops the debug line and
// the warning.
func Prepare(data []byte, filename string, log logger.Logger) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	if log == nil {
		log = logger.Nop()
	}
	p := &prep{data: data, filename: filename, log: log, line: 1, col: 1, prelude: true}
	if err := p.scan(); err != nil {
		return nil, err
	}
	if len(p.edits) == 0 {
		return data, nil
	}
	return p.apply(), nil
}

// directive is one %YAML line in the prelude that is open now.
type directive struct {
	start int // first byte of "%YAML"; a BOM on the line is kept
	end   int // index of the line break, or len(data)
	line  int
	col   int
	major int
	minor int
	text  string // literal version text, such as "1.2" or "01.02"
}

type edit struct{ start, end int }

type prep struct {
	data     []byte
	filename string
	log      logger.Logger
	i        int
	line     int
	col      int

	prelude bool
	pending []directive
	edits   []edit

	quote     byte // '"' or '\'' while a quoted scalar is open
	atToken   bool
	inPlain   bool
	plainAt   int // column where the plain scalar started
	flowDepth int

	inBlock     bool
	blockIndent int // spaces required of content; 0 with blockAuto means "not chosen yet"
	blockAuto   bool
}

func (p *prep) scan() error {
	p.atToken = true
	for p.i < len(p.data) || p.prelude {
		if p.i >= len(p.data) {
			return p.commit(false)
		}
		if p.quote != 0 {
			p.scanQuote()
			continue
		}
		if p.col == 1 {
			p.skipBOM()
			if p.i >= len(p.data) {
				continue
			}
			if p.inBlock && p.feedBlockLine() {
				continue
			}
			switch {
			case p.atMarker('-'):
				if err := p.onDocStart(); err != nil {
					return err
				}
				continue
			case p.atMarker('.'):
				if err := p.onDocEnd(); err != nil {
					return err
				}
				continue
			case p.prelude:
				if err := p.feedPreludeLine(); err != nil {
					return err
				}
				continue
			case p.inPlain:
				kept, consumed := p.plainLine()
				if consumed {
					continue
				}
				if !kept {
					p.inPlain = false
					p.atToken = true
				}
			default:
				p.atToken = true
			}
		}
		if p.atToken {
			if p.scanToken() {
				continue
			}
		}
		if p.inPlain {
			if !p.feedPlain() {
				p.inPlain = false
			}
			continue
		}
		p.afterScalar()
	}
	return nil
}

func (p *prep) onDocStart() error {
	if err := p.commit(p.prelude); err != nil {
		return err
	}
	p.prelude = false
	p.inPlain = false
	p.atToken = true
	p.skipMarkerLine()
	return nil
}

func (p *prep) onDocEnd() error {
	// A prelude closed by ... was not closed by ---. 1.x directives stay in
	// the text. A major version other than 1 is still reported here.
	if err := p.commit(false); err != nil {
		return err
	}
	p.prelude = true
	p.pending = nil
	p.inPlain = false
	p.inBlock = false
	p.atToken = true
	p.skipMarkerLine()
	return nil
}

// feedPreludeLine classifies the line at p.i. A content line ends the prelude
// and is left in place so the next iteration reads it as document body.
func (p *prep) feedPreludeLine() error {
	if p.blankOrCommentLine() {
		p.skipToNextLine()
		return nil
	}
	if p.data[p.i] == '%' {
		if d, ok := p.matchYAML(); ok {
			p.pending = append(p.pending, d)
		}
		p.skipToNextLine()
		return nil
	}
	if err := p.commit(false); err != nil {
		return err
	}
	p.prelude = false
	p.atToken = true
	return nil
}

// commit applies the single %YAML directive in this prelude, if any.
// docStart is true only when --- closed the prelude. Without that marker a
// 1.x directive is left for go-yaml, so a file that is not a directive plus
// a document does not start parsing just because the directive was removed.
func (p *prep) commit(docStart bool) error {
	dirs := p.pending
	p.pending = nil
	// Two %YAML lines in one prelude are go-yaml's duplicate error. Leaving
	// the bytes alone keeps that message and its line number.
	if len(dirs) != 1 {
		return nil
	}
	d := dirs[0]
	if d.major != 1 {
		return fmt.Errorf("YAML/JSON syntax error in %s:%d:%d: unsupported %%YAML %s; fyaml only parses YAML 1.x",
			p.filename, d.line, d.col, d.text)
	}
	// 1.0 still fails inside go-yaml. 1.1 already parses. Neither is rewritten.
	if d.minor < 2 || !docStart {
		return nil
	}
	p.edits = append(p.edits, edit{start: d.start, end: d.end})
	if d.minor == 2 {
		p.log.Debugf("%s declares %%YAML %s; parsing as YAML 1.2", p.filename, d.text)
		return nil
	}
	p.log.Warnf("%s declares %%YAML %s; fyaml parses it as YAML 1.2", p.filename, d.text)
	p.log.Debugf("%s declares %%YAML %s; parsing as YAML 1.2", p.filename, d.text)
	return nil
}

// matchYAML reports a directive go-yaml would accept as %YAML major.minor.
// A component longer than two digits is refused here so go-yaml still reports
// "extremely long version number". Junk after the version is left alone too.
func (p *prep) matchYAML() (directive, bool) {
	start := p.i
	if start+5 > len(p.data) || string(p.data[start:start+5]) != "%YAML" {
		return directive{}, false
	}
	j := start + 5
	if j >= len(p.data) || !isBlank(p.data[j]) {
		return directive{}, false
	}
	for j < len(p.data) && isBlank(p.data[j]) {
		j++
	}
	verStart := j
	major, j, ok := readVersion(p.data, j)
	if !ok || j >= len(p.data) || p.data[j] != '.' {
		return directive{}, false
	}
	j++
	minor, j, ok := readVersion(p.data, j)
	if !ok {
		return directive{}, false
	}
	verEnd := j
	if j < len(p.data) && isBlank(p.data[j]) {
		for j < len(p.data) && isBlank(p.data[j]) {
			j++
		}
		if j < len(p.data) && p.data[j] == '#' {
			for j < len(p.data) && !isBreak(p.data[j]) {
				j++
			}
		}
	}
	if j < len(p.data) && !isBreak(p.data[j]) {
		return directive{}, false
	}
	return directive{
		start: start,
		end:   j,
		line:  p.line,
		col:   p.col,
		major: major,
		minor: minor,
		text:  string(p.data[verStart:verEnd]),
	}, true
}

func readVersion(data []byte, j int) (int, int, bool) {
	if j >= len(data) || !isDigit(data[j]) {
		return 0, j, false
	}
	n := int(data[j] - '0')
	j++
	if j < len(data) && isDigit(data[j]) {
		n = n*10 + int(data[j]-'0')
		j++
	}
	if j < len(data) && isDigit(data[j]) {
		return 0, j, false
	}
	return n, j, true
}

func (p *prep) blankOrCommentLine() bool {
	j := p.i
	for j < len(p.data) && isBlank(p.data[j]) {
		j++
	}
	if j >= len(p.data) || isBreak(p.data[j]) {
		return true
	}
	return p.data[j] == '#'
}

// atMarker reports a --- or ... indicator. kind is '-' or '.'.
// go-yaml requires the third character to be followed by a space, a break, or
// the end of the buffer. A tab or an immediate comment does not count.
func (p *prep) atMarker(kind byte) bool {
	if p.i+2 >= len(p.data) {
		return false
	}
	if p.data[p.i] != kind || p.data[p.i+1] != kind || p.data[p.i+2] != kind {
		return false
	}
	if p.i+3 >= len(p.data) {
		return true
	}
	c := p.data[p.i+3]
	return c == ' ' || c == '\n' || c == '\r'
}

func (p *prep) skipMarkerLine() {
	p.i += 3
	p.col += 3
	p.skipToBreak()
	p.consumeBreak()
}

// scanToken reads one token at p.i. It returns true when the caller should
// start the next loop iteration, and false when a plain scalar was started
// and still needs feedPlain.
func (p *prep) scanToken() bool {
	p.skipBlanks()
	if p.i >= len(p.data) {
		return true
	}
	c := p.data[p.i]
	switch c {
	case '#':
		p.skipToBreak()
		return true
	case '"', '\'':
		p.quote = c
		p.advance()
		p.atToken = false
		return true
	case '|', '>':
		if p.startBlock() {
			return true
		}
	case '[', '{':
		p.flowDepth++
		p.advance()
		p.atToken = true
		return true
	case ']', '}':
		if p.flowDepth > 0 {
			p.flowDepth--
		}
		p.advance()
		p.atToken = false
		return true
	case ',':
		p.advance()
		p.atToken = true
		return true
	case '-', '?':
		if p.indicator() {
			return true
		}
	case ':':
		// A colon at the start of a token is a value indicator ("? key" / ": value"),
		// not a plain scalar. feedPlain would refuse to consume it.
		if p.colonEnds() {
			p.advance()
			p.atToken = true
			return true
		}
	case '\n', '\r':
		p.consumeBreak()
		return true
	}
	p.inPlain = true
	p.plainAt = p.col
	p.atToken = false
	return false
}

// indicator consumes a block entry '-' or an explicit key '?' when the next
// byte shows it is an indicator and not the start of a plain scalar.
func (p *prep) indicator() bool {
	if p.i+1 < len(p.data) {
		next := p.data[p.i+1]
		if !isBlank(next) && !isBreak(next) {
			return false
		}
	}
	p.advance()
	p.atToken = true
	return true
}

// feedPlain consumes one plain-scalar byte or break.
// It returns false when the scalar has ended and the current byte must be
// scanned again.
func (p *prep) feedPlain() bool {
	// Document markers at column 1 are classified before feedPlain runs.
	c := p.data[p.i]
	if c == '#' && p.prevBlank() {
		return false
	}
	if c == ':' && p.colonEnds() {
		return false
	}
	if p.flowDepth > 0 && isFlowEnd(c) {
		return false
	}
	p.advance()
	return true
}

func (p *prep) colonEnds() bool {
	next := p.i + 1
	if next >= len(p.data) {
		return true
	}
	c := p.data[next]
	if isBlank(c) || isBreak(c) {
		return true
	}
	return p.flowDepth > 0 && isFlowEnd(c)
}

func (p *prep) prevBlank() bool {
	prev := p.data[p.i-1]
	return isBlank(prev) || isBreak(prev)
}

// plainLine decides whether the line at column 1 continues the open plain
// scalar. An empty or whitespace-only line is consumed. A line that ends the
// scalar is left at p.i.
func (p *prep) plainLine() (keep, consumed bool) {
	j := p.i
	blanks := 0
	for j < len(p.data) && isBlank(p.data[j]) {
		blanks++
		j++
	}
	if j >= len(p.data) || isBreak(p.data[j]) {
		p.skipToNextLine()
		return true, true
	}
	if p.data[j] == '#' || blanks+1 < p.plainAt {
		return false, false
	}
	return true, false
}

func (p *prep) afterScalar() {
	c := p.data[p.i]
	switch {
	case isBreak(c):
		p.consumeBreak()
	case isBlank(c):
		p.advance()
	case c == '#':
		p.skipToBreak()
	case c == ':' && p.colonEnds():
		p.advance()
		p.atToken = true
	case c == '[' || c == '{':
		p.flowDepth++
		p.advance()
		p.atToken = true
	case c == ']' || c == '}':
		if p.flowDepth > 0 {
			p.flowDepth--
		}
		p.advance()
		p.atToken = false
	case c == ',':
		p.advance()
		p.atToken = true
	default:
		// Keep the scan moving. The next iteration takes this byte as a token.
		p.atToken = true
	}
}

func (p *prep) scanQuote() {
	for p.i < len(p.data) {
		c := p.data[p.i]
		if p.quote == '"' && c == '\\' {
			p.advance()
			if p.i < len(p.data) {
				p.advance()
			}
			continue
		}
		if p.quote == '\'' && c == '\'' && p.i+1 < len(p.data) && p.data[p.i+1] == '\'' {
			p.advance()
			p.advance()
			continue
		}
		if c == p.quote {
			p.advance()
			p.quote = 0
			p.atToken = false
			p.inPlain = false
			return
		}
		p.advance()
	}
}

// startBlock consumes a block-scalar header when the rest of the line is one.
func (p *prep) startBlock() bool {
	indent, ok := p.parseBlockHeader()
	if !ok {
		return false
	}
	p.inBlock = true
	p.inPlain = false
	p.atToken = false
	if indent > 0 {
		p.blockAuto = false
		p.blockIndent = indent
	} else {
		p.blockAuto = true
		p.blockIndent = 0
	}
	return true
}

// parseBlockHeader parses the indicators after '|' or '>' and consumes the line
// when they form a legal header. The returned indent is 0 when it is automatic.
func (p *prep) parseBlockHeader() (int, bool) {
	j := p.i + 1
	indent := 0
	chomp := false
	for n := 0; n < 2 && j < len(p.data); n++ {
		c := p.data[j]
		switch {
		case c >= '1' && c <= '9' && indent == 0:
			indent = int(c - '0')
			j++
		case (c == '+' || c == '-') && !chomp:
			chomp = true
			j++
		default:
			n = 2
		}
	}
	for j < len(p.data) && isBlank(p.data[j]) {
		j++
	}
	if j < len(p.data) && p.data[j] == '#' {
		for j < len(p.data) && !isBreak(p.data[j]) {
			j++
		}
	}
	if j < len(p.data) && !isBreak(p.data[j]) {
		return 0, false
	}
	p.i = j
	if p.i < len(p.data) && isBreak(p.data[p.i]) {
		p.consumeBreak()
	} else {
		p.col = 1
	}
	return indent, true
}

// feedBlockLine consumes one content line of a block scalar.
// It returns false when this line ends the scalar and must be scanned again.
func (p *prep) feedBlockLine() bool {
	j := p.i
	spaces := 0
	for j < len(p.data) && p.data[j] == ' ' {
		spaces++
		j++
	}
	empty := j >= len(p.data) || isBreak(p.data[j])
	if p.blockAuto && p.blockIndent == 0 {
		if empty {
			p.skipToNextLine()
			return true
		}
		// Content has to be indented. A column-0 line, including a document
		// marker, ends the scalar.
		if spaces == 0 {
			p.inBlock = false
			return false
		}
		p.blockIndent = spaces
		p.skipToNextLine()
		return true
	}
	if !empty && spaces < p.blockIndent {
		p.inBlock = false
		return false
	}
	p.skipToNextLine()
	return true
}

func (p *prep) skipBlanks() {
	for p.i < len(p.data) && isBlank(p.data[p.i]) {
		p.advance()
	}
}

func (p *prep) skipToBreak() {
	for p.i < len(p.data) && !isBreak(p.data[p.i]) {
		p.advance()
	}
}

func (p *prep) skipToNextLine() {
	p.skipToBreak()
	p.consumeBreak()
}

func (p *prep) consumeBreak() {
	if p.i >= len(p.data) {
		return
	}
	if p.data[p.i] == '\r' {
		p.i++
		if p.i < len(p.data) && p.data[p.i] == '\n' {
			p.i++
		}
		p.line++
		p.col = 1
		return
	}
	if p.data[p.i] == '\n' {
		p.i++
		p.line++
		p.col = 1
	}
}

func (p *prep) advance() {
	c := p.data[p.i]
	if c == '\r' || c == '\n' {
		p.consumeBreak()
		return
	}
	if c < 0x80 {
		p.i++
		p.col++
		return
	}
	_, size := utf8.DecodeRune(p.data[p.i:])
	p.i += size
	p.col++
}

func (p *prep) skipBOM() {
	if p.i+2 < len(p.data) && p.data[p.i] == 0xEF && p.data[p.i+1] == 0xBB && p.data[p.i+2] == 0xBF {
		p.i += 3
	}
}

func (p *prep) apply() []byte {
	out := append([]byte(nil), p.data...)
	for n := len(p.edits) - 1; n >= 0; n-- {
		e := p.edits[n]
		out = append(out[:e.start], out[e.end:]...)
	}
	return out
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }
func isBreak(c byte) bool { return c == '\n' || c == '\r' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isFlowEnd(c byte) bool {
	return c == ',' || c == '[' || c == ']' || c == '{' || c == '}'
}
