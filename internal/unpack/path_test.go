package unpack_test

import (
	"errors"
	"github.com/jksmth/fyaml/v2/internal/unpack"
	"reflect"
	"runtime"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestParseSplitPath(t *testing.T) {
	tests := []struct {
		in   string
		want []unpack.SplitSeg
	}{
		{in: "jobs", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "jobs"}}},
		{in: "jobs.*", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "jobs"}, {Kind: unpack.SegWild}}},
		{in: "services.*.environment", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "services"}, {Kind: unpack.SegWild}, {Kind: unpack.SegField, Key: "environment"}}},
		{in: `config["app.yaml"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "config"}, {Kind: unpack.SegField, Key: "app.yaml"}}},
		{in: `["app.yaml"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "app.yaml"}}},
		{in: "groups[name]", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "groups"}, {Kind: unpack.SegGroupBy, Key: "name"}}},
		{in: "rules[labels.severity]", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "rules"}, {Kind: unpack.SegGroupBy, Key: "labels.severity"}}},
		{in: "items[]", want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "items"}, {Kind: unpack.SegPositional}}},
		{in: ""},
		{in: "jobs."},
		{in: ".jobs"},
		{in: "jobs.**"},
		{in: `config['app.yaml']`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "config"}, {Kind: unpack.SegField, Key: "app.yaml"}}},
		{in: `["a.b"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a.b"}}},
		{in: `["a]b"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a]b"}}},
		{in: `["a.b[c]"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a.b[c]"}}},
		{in: `['say "hi"']`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: `say "hi"`}}},
		{in: `["a'b"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a'b"}}},
		{in: `[]`, want: []unpack.SplitSeg{{Kind: unpack.SegPositional}}},
		{in: `[name]`, want: []unpack.SplitSeg{{Kind: unpack.SegGroupBy, Key: "name"}}},
		{in: `["a"]["b"]`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a"}, {Kind: unpack.SegField, Key: "b"}}},
		{in: `a["b.c"].d`, want: []unpack.SplitSeg{{Kind: unpack.SegField, Key: "a"}, {Kind: unpack.SegField, Key: "b.c"}, {Kind: unpack.SegField, Key: "d"}}},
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
			got, err := unpack.ParseSplitPath(tt.in)
			if tt.want == nil {
				if !errors.Is(err, unpack.ErrInvalidSplitPath) {
					t.Fatalf("error = %v, want unpack.ErrInvalidSplitPath", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("unpack.ParseSplitPath = %#v, %v, want %#v", got, err, tt.want)
			}
		})
	}
}

func TestJoinPath_ParsesAsSplit(t *testing.T) {
	keys := []string{"jobs", "my key", " pad ", "a/b", "build:linux", "<<", "@x", "app.yaml", "", "*", "**", "x*", "a[0]", "]", `say "hi"`, "it's", "é"}
	for _, key := range keys {
		for _, parent := range []string{"", "config", `["a.b"]`} {
			path := unpack.JoinPath(parent, &yaml.Node{Kind: yaml.ScalarNode, Value: key})
			got, err := unpack.ParseSplitPath(path)
			if err != nil {
				t.Errorf("unpack.ParseSplitPath(%q): %v", path, err)
				continue
			}
			if last := got[len(got)-1]; last != (unpack.SplitSeg{Kind: unpack.SegField, Key: key}) {
				t.Errorf("%q parsed as %#v, want key %q", path, last, key)
			}
			if parent != "" && len(got) != 2 {
				t.Errorf("%q has %d segments, want 2", path, len(got))
			}
		}
	}
	both := `say "hi" it's`
	path := unpack.JoinPath("", &yaml.Node{Kind: yaml.ScalarNode, Value: both})
	if _, err := unpack.ParseSplitPath(path); !errors.Is(err, unpack.ErrInvalidSplitPath) {
		t.Errorf("both-quote key %q displayed as %q, want unpack.ErrInvalidSplitPath", both, path)
	}
}

func TestUnsafeNameReason_WindowsCharacters(t *testing.T) {
	for _, name := range []string{"a<b", "a>b", "build:linux", `say"hi`, "a|b", "a?b", "a*b"} {
		reason, _ := unpack.UnsafeNameReason(name)
		if got, want := reason == unpack.ReasonUnsafeName, runtime.GOOS == "windows"; got != want {
			t.Errorf("unpack.UnsafeNameReason(%q) unsafe = %v, want %v on %s", name, got, want, runtime.GOOS)
		}
	}
}
