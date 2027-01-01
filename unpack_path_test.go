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
		{in: "jobs", want: []splitSeg{{kind: segField, key: "jobs"}}},
		{in: "jobs.*", want: []splitSeg{{kind: segField, key: "jobs"}, {kind: segWild}}},
		{in: "services.*.environment", want: []splitSeg{{kind: segField, key: "services"}, {kind: segWild}, {kind: segField, key: "environment"}}},
		{in: `config["app.yaml"]`, want: []splitSeg{{kind: segField, key: "config"}, {kind: segField, key: "app.yaml"}}},
		{in: `["app.yaml"]`, want: []splitSeg{{kind: segField, key: "app.yaml"}}},
		{in: "groups[name]", want: []splitSeg{{kind: segField, key: "groups"}, {kind: segGroupBy, key: "name"}}},
		{in: "rules[labels.severity]", want: []splitSeg{{kind: segField, key: "rules"}, {kind: segGroupBy, key: "labels.severity"}}},
		{in: "items[]", want: []splitSeg{{kind: segField, key: "items"}, {kind: segPositional}}},
		{in: ""},
		{in: "jobs."},
		{in: ".jobs"},
		{in: "jobs.**"},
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

func TestParseSplitPath_QuotedAndListForms(t *testing.T) {
	tests := []struct {
		in   string
		want []splitSeg
	}{
		{in: `config["app.yaml"]`, want: []splitSeg{{kind: segField, key: "config"}, {kind: segField, key: "app.yaml"}}},
		{in: `config['app.yaml']`, want: []splitSeg{{kind: segField, key: "config"}, {kind: segField, key: "app.yaml"}}},
		{in: `["a.b"]`, want: []splitSeg{{kind: segField, key: "a.b"}}},
		{in: `["a]b"]`, want: []splitSeg{{kind: segField, key: "a]b"}}},
		{in: `["a.b[c]"]`, want: []splitSeg{{kind: segField, key: "a.b[c]"}}},
		{in: `['say "hi"']`, want: []splitSeg{{kind: segField, key: `say "hi"`}}},
		{in: `["a'b"]`, want: []splitSeg{{kind: segField, key: "a'b"}}},
		{in: `[]`, want: []splitSeg{{kind: segPositional}}},
		{in: `[name]`, want: []splitSeg{{kind: segGroupBy, key: "name"}}},
		{in: `items[]`, want: []splitSeg{{kind: segField, key: "items"}, {kind: segPositional}}},
		{in: `groups[name]`, want: []splitSeg{{kind: segField, key: "groups"}, {kind: segGroupBy, key: "name"}}},
		{in: `["a"]["b"]`, want: []splitSeg{{kind: segField, key: "a"}, {kind: segField, key: "b"}}},
		{in: `a["b.c"].d`, want: []splitSeg{{kind: segField, key: "a"}, {kind: segField, key: "b.c"}, {kind: segField, key: "d"}}},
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
			if last := got[len(got)-1]; last != (splitSeg{kind: segField, key: key}) {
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
