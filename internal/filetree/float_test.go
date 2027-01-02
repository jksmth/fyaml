package filetree

import (
	"math"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestFormatFloat_KeepsFloatSpelling(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{1, "1.0"},
		{1000, "1000.0"},
		{1e-7, "1.0e-07"},
		{2.5, "2.5"},
		{1e6, "1.0e+06"},
		{-1, "-1.0"},
		{math.Copysign(0, -1), "-0.0"},
		{math.Inf(1), ".inf"},
		{math.Inf(-1), "-.inf"},
		{math.NaN(), ".nan"},
	}
	for _, tt := range tests {
		if got := formatFloat(tt.in); got != tt.want {
			t.Errorf("formatFloat(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestEncodeYAML_NormalizedFloatsReparseAsFloats(t *testing.T) {
	src := "whole: 1.0\nexp: 1e3\ntiny: 1e-7\nfrac: 2.5\n" +
		"1.0: a\n1e3: b\n1e-7: c\n2.5: d\n1: e\n"
	resolved, err := ResolveNode(parseContent(t, src), nil)
	assertNoError(t, err)
	got, err := EncodeYAML(resolved, &Options{NormalizeValues: true})
	assertNoError(t, err)
	want := "1.0e-07: c\n1: e\n1.0: a\n2.5: d\n1000.0: b\n" +
		"exp: 1000.0\nfrac: 2.5\ntiny: 1.0e-07\nwhole: 1.0\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	assertFloatsReparse(t, got)
}

func TestEncodeJSON_NormalizedFloatKeysKeepFloatSpelling(t *testing.T) {
	resolved, err := ResolveNode(parseContent(t, "1.0: a\n1e3: b\n1e-7: c\nwhole: 1.0\n"), nil)
	assertNoError(t, err)
	got, err := EncodeJSON(resolved, &Options{NormalizeValues: true})
	assertNoError(t, err)
	compact := compactJSON(got)
	if compact != `{"1.0e-07":"c","1.0":"a","1000.0":"b","whole":1}` {
		t.Fatalf("got %s", compact)
	}
}

func assertFloatsReparse(t *testing.T, doc []byte) {
	t.Helper()
	var n yaml.Node
	assertNoError(t, yaml.Unmarshal(doc, &n))
	root := n.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		switch key.Value {
		case "1":
			assertScalarKind(t, key, "int")
		case "exp", "frac", "tiny", "whole":
			assertScalarKind(t, val, "float")
		default:
			assertScalarKind(t, key, "float")
		}
	}
}

func assertScalarKind(t *testing.T, n *yaml.Node, want string) {
	t.Helper()
	v, err := ScalarValue(n)
	assertNoError(t, err)
	switch want {
	case "int":
		switch v.(type) {
		case int, int64, uint64:
			return
		}
	case "float":
		if _, ok := v.(float64); ok {
			return
		}
	}
	t.Fatalf("%q reparsed as %T (%v), want %s", n.Value, v, v, want)
}

func TestFormatFloat_SpellingHasDotUnlessSpecial(t *testing.T) {
	for _, f := range []float64{0, 1, -2, 1e-7, 1e20, 9.0} {
		s := formatFloat(f)
		if !strings.Contains(s, ".") {
			t.Errorf("formatFloat(%v) = %q, want a decimal point", f, s)
		}
	}
}
