package fyaml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_JSON_NonFiniteValues(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"inf", map[string]string{"a/x.yml": "i: .inf\n"},
			".inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"negative inf", map[string]string{"a/x.yml": "i: -.inf\n"},
			"-.inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"nan", map[string]string{"a/x.yml": "i: .nan\n"},
			".nan at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"plus inf", map[string]string{"a/x.yml": "i: +.inf\n"},
			"+.inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"Inf", map[string]string{"a/x.yml": "i: .Inf\n"},
			".Inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"INF", map[string]string{"a/x.yml": "i: .INF\n"},
			".INF at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"NaN", map[string]string{"a/x.yml": "i: .NaN\n"},
			".NaN at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"NAN", map[string]string{"a/x.yml": "i: .NAN\n"},
			".NAN at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"negative Inf", map[string]string{"a/x.yml": "i: -.Inf\n"},
			"-.Inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"included file", map[string]string{
			"a.yml":     "x: !include .vals.yml\n",
			".vals.yml": "n: .nan\n",
		}, ".nan at .vals.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"nested in a list", map[string]string{"a/x.yml": "items: [1, .inf, 2]\n"},
			".inf at a/x.yml:1:12 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"first of two values", map[string]string{"a/x.yml": "a: .nan\nb: .inf\n"},
			".nan at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
	}
	for _, tt := range tests {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			t.Run(tt.name+"/"+string(mode), func(t *testing.T) {
				_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
					Dir: createTestDir(t, tt.files), Format: fyaml.FormatJSON, Mode: mode,
				})
				if err == nil || err.Error() != tt.want {
					t.Fatalf("error = %v, want %s", err, tt.want)
				}
			})
		}
	}
}

func TestPack_JSON_NonFiniteKeysBecomeStrings(t *testing.T) {
	dir := createTestDir(t, map[string]string{"k.yml": ".inf: 1\n.nan: 2\n-.inf: 3\n"})
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, Mode: mode})
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		want := "{\n  \".inf\": 1,\n  \".nan\": 2,\n  \"-.inf\": 3\n}"
		if string(got) != want {
			t.Errorf("%s JSON got:\n%s\nwant:\n%s", mode, got, want)
		}
	}
}

func TestPack_YAML_NonFiniteValuesUnchanged(t *testing.T) {
	files := map[string]string{
		"a/x.yml":   "i: .inf\nn: .nan\nm: -.inf\n",
		"list.yml":  "items: [1, .inf, .nan]\n",
		"keys.yml":  ".inf: 1\n.nan: 2\n",
		"inc.yml":   "x: !include .vals.yml\n",
		".vals.yml": "n: .NaN\n",
	}
	dir := createTestDir(t, files)
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatYAML, Mode: mode})
		if err != nil {
			t.Fatalf("%s YAML: %v", mode, err)
		}
		text := string(got)
		for _, piece := range []string{".inf", ".nan", "-.inf", ".NaN"} {
			if !strings.Contains(text, piece) {
				t.Errorf("%s YAML missing %q:\n%s", mode, piece, text)
			}
		}
	}
}

func TestPack_JSON_ReplacedNonFiniteValue(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml": "i: .inf\n",
		"@b.yml": "i: 1\n",
	})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, Mode: fyaml.ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"i\": 1\n}"; string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
