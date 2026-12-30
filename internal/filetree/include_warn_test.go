package filetree

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

func TestWarnDisabledIncludes_Repro(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		mode    Mode
		wantOut string
		wantLog string
	}{
		{
			name:    "include preserve",
			body:    "x: !include nope.yml\n",
			mode:    ModePreserve,
			wantOut: "x: !include nope.yml\n",
			wantLog: "[WARN] !include at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "include canonical",
			body:    "x: !include nope.yml\n",
			mode:    ModeCanonical,
			wantOut: "x: nope.yml\n",
			wantLog: "[WARN] !include at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "include-text preserve",
			body:    "x: !include-text nope.txt\n",
			mode:    ModePreserve,
			wantOut: "x: !include-text nope.txt\n",
			wantLog: "[WARN] !include-text at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "include-text canonical",
			body:    "x: !include-text nope.txt\n",
			mode:    ModeCanonical,
			wantOut: "x: nope.txt\n",
			wantLog: "[WARN] !include-text at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "directive preserve",
			body:    "x: <<include(nope.txt)>>\n",
			mode:    ModePreserve,
			wantOut: "x: <<include(nope.txt)>>\n",
			wantLog: "[WARN] <<include()>> at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "directive canonical",
			body:    "x: <<include(nope.txt)>>\n",
			mode:    ModeCanonical,
			wantOut: "x: <<include(nope.txt)>>\n",
			wantLog: "[WARN] <<include()>> at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "embedded preserve",
			body:    "x: echo <<include(nope.txt)>>\n",
			mode:    ModePreserve,
			wantOut: "x: echo <<include(nope.txt)>>\n",
			wantLog: "[WARN] <<include()>> at m.yml:1:4 requires --enable-includes to process it\n",
		},
		{
			name:    "embedded canonical",
			body:    "x: echo <<include(nope.txt)>>\n",
			mode:    ModeCanonical,
			wantOut: "x: echo <<include(nope.txt)>>\n",
			wantLog: "[WARN] <<include()>> at m.yml:1:4 requires --enable-includes to process it\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, map[string]string{"m.yml": tt.body}, nil)
			var logs bytes.Buffer
			opts := &Options{
				PackDir: dir,
				Mode:    tt.mode,
				Logger:  logger.New(&logs, false),
			}
			tree, err := NewTree(dir)
			assertNoError(t, err)
			result, err := tree.Marshal(opts)
			assertNoError(t, err)
			if logs.String() != tt.wantLog {
				t.Fatalf("log = %q, want %q", logs.String(), tt.wantLog)
			}
			out := dumpResult(t, result, opts)
			if out != tt.wantOut {
				t.Fatalf("output = %q, want %q", out, tt.wantOut)
			}
		})
	}
}

func TestWarnDisabledIncludes_OncePerOccurrence(t *testing.T) {
	body := "a: !include a.yml\nb: !include-text b.txt\nc: <<include(c.txt)>>\nd: keep <<include(c.txt)>> please\nitems:\n  - !include d.yml\n"
	dir := createTestDir(t, map[string]string{"m.yml": body}, nil)
	var logs bytes.Buffer
	opts := &Options{PackDir: dir, Mode: ModePreserve, Logger: logger.New(&logs, false)}
	tree, err := NewTree(dir)
	assertNoError(t, err)
	result, err := tree.Marshal(opts)
	assertNoError(t, err)
	out := dumpResult(t, result, opts)
	if out != body {
		t.Fatalf("output changed:\n%s", out)
	}
	got := logs.String()
	for _, want := range []string{
		"[WARN] !include at m.yml:1:4 requires --enable-includes to process it",
		"[WARN] !include-text at m.yml:2:4 requires --enable-includes to process it",
		"[WARN] <<include()>> at m.yml:3:4 requires --enable-includes to process it",
		"[WARN] <<include()>> at m.yml:4:4 requires --enable-includes to process it",
		"[WARN] !include at m.yml:6:5 requires --enable-includes to process it",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q\n%s", want, got)
		}
	}
	if strings.Count(got, "[WARN]") != 5 {
		t.Fatalf("warnings = %q", got)
	}
}

func TestWarnDisabledIncludes_EnabledIsSilent(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"shared/defaults.yml": "timeout: 30\n",
		"m.yml":               "config: !include shared/defaults.yml\n",
	}, nil)
	var logs bytes.Buffer
	opts := &Options{
		PackDir:        dir,
		Chroot:         dir,
		EnableIncludes: true,
		Mode:           ModeCanonical,
		Logger:         logger.New(&logs, true),
	}
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)
	if strings.Contains(logs.String(), "--enable-includes") {
		t.Fatalf("warning while includes are enabled:\n%s", logs.String())
	}
	cfg := getNestedMap(t, got, "config")
	if cfg["timeout"] != 30 {
		t.Fatalf("include was not processed: %#v", got)
	}
}

func TestWarnDisabledIncludes_Direct(t *testing.T) {
	var logs bytes.Buffer
	opts := &Options{Logger: logger.New(&logs, false)}
	warnDisabledIncludes(nil, "m.yml", opts)
	warnDisabledIncludes(&yaml.Node{}, "m.yml", nil)
	if logs.Len() != 0 {
		t.Fatalf("log = %q", logs.String())
	}

	doc := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!include",
		Line: 2, Column: 1,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "cmd"},
			{Kind: yaml.ScalarNode, Tag: "!include-text", Value: "a.txt", Line: 3, Column: 3},
			{Kind: yaml.ScalarNode, Value: "<< include(a.sh)>>"},
			{Kind: yaml.ScalarNode, Value: "<<include(a.sh)>> <<include(b.sh)>>", Line: 9, Column: 1},
			{
				Kind: yaml.SequenceNode,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Value: "<<include(c.txt)>>", Line: 4, Column: 5},
				},
			},
		},
	}
	warnDisabledIncludes(doc, "sub/m.yml", opts)
	got := logs.String()
	for _, want := range []string{
		"[WARN] !include at sub/m.yml:2:1 requires --enable-includes to process it",
		"[WARN] !include-text at sub/m.yml:3:3 requires --enable-includes to process it",
		"[WARN] <<include()>> at sub/m.yml requires --enable-includes to process it",
		"[WARN] <<include()>> at sub/m.yml:9:1 requires --enable-includes to process it",
		"[WARN] <<include()>> at sub/m.yml:4:5 requires --enable-includes to process it",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q\n%s", want, got)
		}
	}
	// One warning for the scalar that holds two directives, not one per directive.
	if strings.Count(got, "[WARN]") != 5 {
		t.Fatalf("warnings = %q", got)
	}
	if includeAt("m.yml", nil) != "m.yml" || includeAt("m.yml", &yaml.Node{}) != "m.yml" {
		t.Fatal("includeAt dropped a file with no position")
	}
}

func TestWarnDisabledIncludes_JSONDirective(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"m.json": "{\"cmd\": \"<<include(a.sh)>>\"}\n",
	}, nil)
	var logs bytes.Buffer
	opts := &Options{PackDir: dir, Mode: ModeCanonical, Logger: logger.New(&logs, false)}
	got, err := packMap(t, dir, opts)
	assertNoError(t, err)
	if got["cmd"] != "<<include(a.sh)>>" {
		t.Fatalf("cmd = %#v", got["cmd"])
	}
	if !strings.Contains(logs.String(), "<<include()>> at m.json:") || !strings.Contains(logs.String(), "--enable-includes") {
		t.Fatalf("log = %q", logs.String())
	}
}

func dumpResult(t *testing.T, result interface{}, opts *Options) string {
	t.Helper()
	var buf bytes.Buffer
	dumper, err := yaml.NewDumper(&buf, opts.DumperOptions()...)
	if err != nil {
		t.Fatalf("NewDumper: %v", err)
	}
	if err := dumper.Dump(result); err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if err := dumper.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}
