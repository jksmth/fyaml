package yamldirective

import (
	"bytes"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/jksmth/fyaml/internal/logger"
)

func TestPrepare_EmptyAndNilLogger(t *testing.T) {
	out, err := Prepare(nil, "svc.yml", nil)
	if err != nil || out != nil {
		t.Fatalf("nil: out=%q err=%v", out, err)
	}
	out, err = Prepare([]byte{}, "svc.yml", nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("empty: out=%q err=%v", out, err)
	}

	in := []byte("%YAML 1.3\n---\nname: svc\n")
	out, err = Prepare(in, "svc.yml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "\n---\nname: svc\n" {
		t.Fatalf("nil logger still rewrites, got %q", out)
	}
}

func TestPrepare_Versions(t *testing.T) {
	var log bytes.Buffer
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr string
		debug   string
		warn    string
	}{
		{
			name: "1.1 unchanged",
			in:   "%YAML 1.1\n---\nname: svc\n",
			want: "%YAML 1.1\n---\nname: svc\n",
		},
		{
			name: "1.0 unchanged",
			in:   "%YAML 1.0\n---\nname: svc\n",
			want: "%YAML 1.0\n---\nname: svc\n",
		},
		{
			name: "leading zeros are 1.1",
			in:   "%YAML 01.1\n---\nname: svc\n",
			want: "%YAML 01.1\n---\nname: svc\n",
		},
		{
			name:  "1.2 blanked",
			in:    "%YAML 1.2\n---\nname: svc\n",
			want:  "\n---\nname: svc\n",
			debug: "svc.yml declares %YAML 1.2; parsing as YAML 1.2",
		},
		{
			name:  "01.02 is minor 2",
			in:    "%YAML 01.02\n---\nname: svc\n",
			want:  "\n---\nname: svc\n",
			debug: "svc.yml declares %YAML 01.02; parsing as YAML 1.2",
		},
		{
			name:  "1.3 warns",
			in:    "%YAML 1.3\n---\nname: svc\n",
			want:  "\n---\nname: svc\n",
			warn:  "svc.yml declares %YAML 1.3; fyaml parses it as YAML 1.2",
			debug: "svc.yml declares %YAML 1.3; parsing as YAML 1.2",
		},
		{
			name: "1.10 warns",
			in:   "%YAML 1.10 # later\n---\nname: svc\n",
			want: "\n---\nname: svc\n",
			warn: "svc.yml declares %YAML 1.10; fyaml parses it as YAML 1.2",
		},
		{
			name:    "2.0 errors",
			in:      "%YAML 2.0\n---\nname: svc\n",
			wantErr: "svc.yml:1:1: unsupported %YAML 2.0",
		},
		{
			name:    "0.1 errors",
			in:      "%YAML 0.1\n---\na: 1\n",
			wantErr: "svc.yml:1:1: unsupported %YAML 0.1",
		},
		{
			name:    "major 2 without document start",
			in:      "%YAML 2.0\nname: svc\n",
			wantErr: "unsupported %YAML 2.0",
		},
		{
			name:    "major 2 closed by document end",
			in:      "%YAML 2.0\n...\nname: svc\n",
			wantErr: "svc.yml:1:1: unsupported %YAML 2.0",
		},
		{
			name: "1.2 without document start stays",
			in:   "%YAML 1.2\nname: svc\n",
			want: "%YAML 1.2\nname: svc\n",
		},
		{
			name: "duplicate 1.1 stays",
			in:   "%YAML 1.1\n%YAML 1.1\n---\nname: svc\n",
			want: "%YAML 1.1\n%YAML 1.1\n---\nname: svc\n",
		},
		{
			name: "duplicate 1.2 stays",
			in:   "%YAML 1.2\n%YAML 1.2\n---\nname: svc\n",
			want: "%YAML 1.2\n%YAML 1.2\n---\nname: svc\n",
		},
		{
			name: "1.1 then 1.2 stays",
			in:   "%YAML 1.1\n%YAML 1.2\n---\nname: svc\n",
			want: "%YAML 1.1\n%YAML 1.2\n---\nname: svc\n",
		},
		{
			name: "long version stays",
			in:   "%YAML 1.100\n---\nname: svc\n",
			want: "%YAML 1.100\n---\nname: svc\n",
		},
		{
			name: "junk after version stays",
			in:   "%YAML 1.2 extra\n---\nname: svc\n",
			want: "%YAML 1.2 extra\n---\nname: svc\n",
		},
		{
			name: "comment without space stays",
			in:   "%YAML 1.2#hi\n---\nname: svc\n",
			want: "%YAML 1.2#hi\n---\nname: svc\n",
		},
		{
			name: "lowercase stays",
			in:   "%yaml 1.2\n---\nname: svc\n",
			want: "%yaml 1.2\n---\nname: svc\n",
		},
		{
			name: "missing dot stays",
			in:   "%YAML 12\n---\nname: svc\n",
			want: "%YAML 12\n---\nname: svc\n",
		},
		{
			name: "no space stays",
			in:   "%YAML1.2\n---\nname: svc\n",
			want: "%YAML1.2\n---\nname: svc\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log.Reset()
			lg := logger.New(&log, true)
			out, err := Prepare([]byte(tt.in), "svc.yml", lg)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tt.want {
				t.Fatalf("got %q, want %q", out, tt.want)
			}
			if tt.debug != "" && !strings.Contains(log.String(), "[DEBUG] "+tt.debug) {
				t.Fatalf("debug log %q missing %q", log.String(), tt.debug)
			}
			if tt.warn != "" && !strings.Contains(log.String(), "[WARN] "+tt.warn) {
				t.Fatalf("warn log %q missing %q", log.String(), tt.warn)
			}
			if tt.warn == "" && strings.Contains(log.String(), "[WARN]") {
				t.Fatalf("unexpected warning: %s", log.String())
			}
		})
	}
}

func TestPrepare_DebugHiddenWithoutVerbose(t *testing.T) {
	var log bytes.Buffer
	lg := logger.New(&log, false)
	out, err := Prepare([]byte("%YAML 1.2\n---\nname: svc\n"), "svc.yml", lg)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "\n---\nname: svc\n" {
		t.Fatalf("got %q", out)
	}
	if log.Len() != 0 {
		t.Fatalf("verbose off should hide the debug line, got %q", log.String())
	}
}

func TestPrepare_PreludeShape(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "comment and tag before directive",
			in:   "# header\n%TAG !e! tag:example.com,2000:app/\n%YAML 1.2\n---\nname: svc\n",
			want: "# header\n%TAG !e! tag:example.com,2000:app/\n\n---\nname: svc\n",
		},
		{
			name: "blank lines and spaced directive",
			in:   "\n# c\n%YAML  1.2\t# note\n---\nname: svc\n",
			want: "\n# c\n\n---\nname: svc\n",
		},
		{
			name: "tab between name and version",
			in:   "%YAML\t1.2\n---\nname: svc\n",
			want: "\n---\nname: svc\n",
		},
		{
			name: "indented percent is not a directive",
			in:   "  %YAML 1.2\nname: svc\n",
			want: "  %YAML 1.2\nname: svc\n",
		},
		{
			name: "comment that mentions the directive",
			in:   "# %YAML 1.2\nname: svc\n",
			want: "# %YAML 1.2\nname: svc\n",
		},
		{
			name: "body directive stays",
			in:   "name: svc\n%YAML 1.2\n",
			want: "name: svc\n%YAML 1.2\n",
		},
		{
			name: "directive on a later document",
			in:   "name: a\n...\n%YAML 1.2\n---\nport: 80\n",
			want: "name: a\n...\n\n---\nport: 80\n",
		},
		{
			name: "both documents",
			in:   "%YAML 1.2\n---\nname: a\n...\n# next\n%YAML 1.3\n---\nport: 80\n",
			want: "\n---\nname: a\n...\n# next\n\n---\nport: 80\n",
		},
		{
			name: "1.1 on the second document stays",
			in:   "name: a\n...\n%YAML 1.1\n---\nport: 80\n",
			want: "name: a\n...\n%YAML 1.1\n---\nport: 80\n",
		},
		{
			name: "crlf",
			in:   "%YAML 1.2\r\n---\r\nname: svc\r\nport: 80\r\n",
			want: "\r\n---\r\nname: svc\r\nport: 80\r\n",
		},
		{
			name: "no trailing newline",
			in:   "%YAML 1.2\n---\nname: svc",
			want: "\n---\nname: svc",
		},
		{
			name: "bom preserved",
			in:   "\uFEFF%YAML 1.2\n---\nname: svc\n",
			want: "\uFEFF\n---\nname: svc\n",
		},
		{
			name: "bom without directive",
			in:   "\uFEFFname: svc\n",
			want: "\uFEFFname: svc\n",
		},
		{
			name: "only a document marker",
			in:   "---\n",
			want: "---\n",
		},
		{
			name: "directive closed by dots is not rewritten",
			in:   "%YAML 1.2\n...\nname: svc\n",
			want: "%YAML 1.2\n...\nname: svc\n",
		},
		{
			name: "block scalar ends before the next document",
			in:   "a: |\n  say \"hello\n...\n%YAML 1.2\n---\nb: 1\n",
			want: "a: |\n  say \"hello\n...\n\n---\nb: 1\n",
		},
		{
			name: "version error names a later line",
			in:   "# c\n\n%YAML 2.0\n---\na: 1\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Prepare([]byte(tt.in), "svc.yml", logger.Nop())
			if tt.name == "version error names a later line" {
				if err == nil || !strings.Contains(err.Error(), "svc.yml:3:1: unsupported %YAML 2.0") {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tt.want {
				t.Fatalf("got %q, want %q", out, tt.want)
			}
		})
	}
}

func TestPrepare_DoesNotTouchScalars(t *testing.T) {
	inputs := []string{
		"note: \"hello\n%YAML 1.2\n\"\nname: svc\n",
		"note: 'hello\n%YAML 1.2\n'\nname: svc\n",
		"note: \"foo\\\"\n%YAML 1.2\n\"\nname: svc\n",
		"a: 'it''s\n%YAML 1.2\n'\nb: 1\n",
		"a: \"foo\\\nbar\"\nb: 1\n",
		"desc: |\n  %YAML 1.2\nname: svc\n",
		"desc: >\n  %YAML 1.2\nname: svc\n",
		"desc: |+\n  %YAML 1.2\n\nname: svc\n",
		"desc: |-2\n  %YAML 1.2\nname: svc\n",
		"desc: |\n  hello\n  ...\n  %YAML 1.2\nname: svc\n",
		"a: [\nhello\n%YAML 1.2\n]\n",
		"a: {\nb: hello\n%YAML 1.2\n}\n",
		"a: {b: hello\n%YAML 1.2}\n",
		"note: hello\n  %YAML 1.2\nname: svc\n",
		"name: svc # %YAML 1.2\nport: 80\n",
		"this is a plain\n%YAML 1.2\n",
		"a: \"foo\n...\n%YAML 1.2\n\"\nb: 1\n",
		"- |\n  %YAML 1.2\n- name\n",
		"items:\n  - plain\n    %YAML 1.2\nname: svc\n",
		"%YAML 1.2\n---\nnote: |\n  %YAML 1.2\nname: svc\n",
		"%YAML 1.2\n---\nnote: \"%YAML 1.2\"\nname: svc\n",
		"? key\n: value\n",
		"- item\n- next\n",
		"http: http://example.com/a\n",
		"a: [hello, \"foo\n%YAML 1.2\n\"]\n",
		"empty: |\n\n  hi\n\nb: 1\n",
		"|foo\n",
		"---#not\nname: svc\n",
		"...\nname: svc\n",
		"\uFEFF",
		"\n\n",
		"# only\n",
		// Coverage for corners the rewrite itself does not care about:
		// empty plain continuation, flow tokens, header comments, UTF-8.
		"hello\n\nworld\n",
		"a: []\n",
		"a: {}\n",
		"a: [1,,2]\n",
		"a: {b:}\n",
		"a:\n  # comment\nb: 1\n",
		"name: svc\n# comment\nport: 80\n",
		"a:\n  ",
		"a: \"hi\" \nb: 1\n",
		"a: \"x\"y\n",
		"a: \"x\"[1]\n",
		"a: | # folded header\n  hi\nb: 1\n",
		"a: |\nb: 1\n",
		"a: |",
		"---",
		"name: café\n",
		"key:",
		"%YAML \n---\na: 1\n",
		"%YAML ",
		"a: 1\rb: 2\r",
		"hello # note\n",
		"-item\n",
	}
	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			out, err := Prepare([]byte(in), "svc.yml", logger.Nop())
			if err != nil {
				t.Fatal(err)
			}
			want := in
			if strings.HasPrefix(in, "%YAML 1.2\n---\n") {
				want = "\n---\n" + strings.TrimPrefix(in, "%YAML 1.2\n---\n")
			}
			if string(out) != want {
				t.Fatalf("got %q, want %q", out, want)
			}
		})
	}
}

func TestPrepare_ParsedValueMatches(t *testing.T) {
	// Inputs go-yaml already accepts. Rewriting must not change the value,
	// and inputs with no prelude directive we handle must stay byte-identical.
	inputs := []string{
		"name: svc\nport: 80\n",
		"# hi\nname: svc\n",
		"%YAML 1.1\n---\nname: svc\nport: 80\n",
		"%TAG !e! tag:example.com,2000:app/\n---\nname: svc\n",
		"# hi\n%YAML 1.1\n---\nname: svc\n",
		"\uFEFFname: svc\n",
		"\uFEFF%YAML 1.1\n---\nname: svc\n",
		"%YAML 1.1\r\n---\r\nname: svc\r\n",
		"note: \"hello\n%YAML 1.2\n\"\nname: svc\n",
		"desc: |\n  %YAML 1.2\nname: svc\n",
		"a: [\nhello\n%YAML 1.2\n]\n",
		"a: {b: hello\n%YAML 1.2}\n",
		"name: svc # %YAML 1.2\n",
		"nested:\n  b: |\n    hi\n  c: 1\n",
		"- |\n  hi\n- x\n",
		"a: |2\n  hi\nb: 1\n",
		"a: >\n  hi\n  there\nb: 1\n",
		"flow: {b: 1, c: 2}\n",
		"seq:\n  - a: 1\n  - b: two\n",
	}
	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			out, err := Prepare([]byte(in), "f.yml", logger.Nop())
			if err != nil {
				t.Fatal(err)
			}
			if in != "%YAML 1.2\n---\nname: svc\n" && string(out) != in {
				// Every input in this list has no 1.2 directive in a prelude.
				t.Fatalf("bytes changed\n in %q\nout %q", in, out)
			}
			var before, after any
			if err := yaml.Load([]byte(in), &before); err != nil {
				t.Fatalf("original: %v", err)
			}
			if err := yaml.Load(out, &after); err != nil {
				t.Fatalf("prepared: %v", err)
			}
			if got, want := dump(t, after), dump(t, before); got != want {
				t.Fatalf("value changed\n got %s\nwant %s", got, want)
			}
		})
	}
}

func TestPrepare_RewrittenDocumentParses(t *testing.T) {
	in := "%YAML 1.2 # yaml 1.2\n# kept\n---\nname: svc\nport: 80\n"
	out, err := Prepare([]byte(in), "svc.yml", logger.Nop())
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Load(out, &v); err != nil {
		t.Fatalf("parse rewritten: %v\nbytes %q", err, out)
	}
	if v["name"] != "svc" || v["port"] != 80 {
		t.Fatalf("value = %#v", v)
	}
	// The comment before --- is still in the buffer, on its original line.
	if !strings.Contains(string(out), "# kept\n---\n") {
		t.Fatalf("comment moved: %q", out)
	}
}

func dump(t *testing.T, v any) string {
	t.Helper()
	var buf bytes.Buffer
	d, err := yaml.NewDumper(&buf, yaml.WithIndent(2))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Dump(v); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
