package fyaml

import (
	"errors"
	"reflect"
	"runtime"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestParseSplitPath(t *testing.T) {
	tests := []struct {
		in   string
		want []splitSeg
	}{
		{in: "jobs", want: []splitSeg{{Kind: segField, Key: "jobs"}}},
		{in: "jobs.*", want: []splitSeg{{Kind: segField, Key: "jobs"}, {Kind: segWild}}},
		{in: "services.*.environment", want: []splitSeg{{Kind: segField, Key: "services"}, {Kind: segWild}, {Kind: segField, Key: "environment"}}},
		{in: `config["app.yaml"]`, want: []splitSeg{{Kind: segField, Key: "config"}, {Kind: segField, Key: "app.yaml"}}},
		{in: `["app.yaml"]`, want: []splitSeg{{Kind: segField, Key: "app.yaml"}}},
		{in: "groups[name]", want: []splitSeg{{Kind: segField, Key: "groups"}, {Kind: segGroupBy, Key: "name"}}},
		{in: "rules[labels.severity]", want: []splitSeg{{Kind: segField, Key: "rules"}, {Kind: segGroupBy, Key: "labels.severity"}}},
		{in: "items[]", want: []splitSeg{{Kind: segField, Key: "items"}, {Kind: segPositional}}},
		{in: ""},
		{in: "jobs."},
		{in: ".jobs"},
		{in: "jobs.**"},
		{in: `config['app.yaml']`, want: []splitSeg{{Kind: segField, Key: "config"}, {Kind: segField, Key: "app.yaml"}}},
		{in: `["a.b"]`, want: []splitSeg{{Kind: segField, Key: "a.b"}}},
		{in: `["a]b"]`, want: []splitSeg{{Kind: segField, Key: "a]b"}}},
		{in: `["a.b[c]"]`, want: []splitSeg{{Kind: segField, Key: "a.b[c]"}}},
		{in: `['say "hi"']`, want: []splitSeg{{Kind: segField, Key: `say "hi"`}}},
		{in: `["a'b"]`, want: []splitSeg{{Kind: segField, Key: "a'b"}}},
		{in: `[]`, want: []splitSeg{{Kind: segPositional}}},
		{in: `[name]`, want: []splitSeg{{Kind: segGroupBy, Key: "name"}}},
		{in: `["a"]["b"]`, want: []splitSeg{{Kind: segField, Key: "a"}, {Kind: segField, Key: "b"}}},
		{in: `a["b.c"].d`, want: []splitSeg{{Kind: segField, Key: "a"}, {Kind: segField, Key: "b.c"}, {Kind: segField, Key: "d"}}},
		{in: `jobs[`},
		{in: `jobs["app`},
		{in: `jobs["app]`},
		{in: `jobs[name`},
		{in: `jobs['app']x`},
		{in: `[`},
		{in: `jobs[]]`},
		{in: `config["app.yaml"]x`},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseSplitPath(tt.in)
			if tt.want == nil {
				if !errors.Is(err, ErrInvalidSplitPath) {
					t.Fatalf("error = %v, want ErrInvalidSplitPath", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseSplitPath = %#v, %v, want %#v", got, err, tt.want)
			}
		})
	}
}

func TestJoinPath_ParsesAsSplit(t *testing.T) {
	keys := []string{"jobs", "my key", " pad ", "a/b", "build:linux", "<<", "@x", "app.yaml", "", "*", "**", "x*", "a[0]", "]", `say "hi"`, "it's", "é"}
	for _, key := range keys {
		for _, parent := range []string{"", "config", `["a.b"]`} {
			path := joinPath(parent, &yaml.Node{Kind: yaml.ScalarNode, Value: key})
			got, err := parseSplitPath(path)
			if err != nil {
				t.Errorf("parseSplitPath(%q): %v", path, err)
				continue
			}
			if last := got[len(got)-1]; last != (splitSeg{Kind: segField, Key: key}) {
				t.Errorf("%q parsed as %#v, want key %q", path, last, key)
			}
			if parent != "" && len(got) != 2 {
				t.Errorf("%q has %d segments, want 2", path, len(got))
			}
		}
	}
	both := `say "hi" it's`
	path := joinPath("", &yaml.Node{Kind: yaml.ScalarNode, Value: both})
	if _, err := parseSplitPath(path); !errors.Is(err, ErrInvalidSplitPath) {
		t.Errorf("both-quote key %q displayed as %q, want ErrInvalidSplitPath", both, path)
	}
}

func TestUnsafeNameReason_WindowsCharacters(t *testing.T) {
	for _, name := range []string{"a<b", "a>b", "build:linux", `say"hi`, "a|b", "a?b", "a*b"} {
		reason, _ := unsafeNameReason(name)
		if got, want := reason == UnpackReasonUnsafeName, runtime.GOOS == "windows"; got != want {
			t.Errorf("unsafeNameReason(%q) unsafe = %v, want %v on %s", name, got, want, runtime.GOOS)
		}
	}
}
