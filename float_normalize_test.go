package fyaml_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
	"go.yaml.in/yaml/v4"
)

// yaml11Float is the YAML 1.1 float production: a decimal float must contain a dot.
var yaml11Float = regexp.MustCompile(`^[-+]?(\.inf|\.nan|([0-9][0-9_]*)?\.[0-9_]*([eE][-+][0-9]+)?)$`)

func TestPack_NormalizedFloatsReparseAsFloats(t *testing.T) {
	src := "whole: 1.0\nexp: 1e3\ntiny: 1e-7\nfrac: 2.5\n" +
		"1.0: a\n1e3: b\n1e-7: c\n2.5: d\n1: e\n"
	dir := createTestDir(t, map[string]string{"n.yml": src})
	packed, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "1.0e-07: c\n1: e\n1.0: a\n2.5: d\n1000.0: b\n" +
		"exp: 1000.0\nfrac: 2.5\ntiny: 1.0e-07\nwhole: 1.0\n"
	if string(packed) != want {
		t.Fatalf("normalized YAML:\n%s\nwant:\n%s", packed, want)
	}

	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "out.yml"), packed, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, version := range []fyaml.YAMLVersion{fyaml.YAMLVersion12, fyaml.YAMLVersion11} {
		again, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
			Dir: out, NormalizeValues: true, YAMLVersion: version,
		})
		if err != nil {
			t.Fatalf("re-pack as YAML %s: %v", version, err)
		}
		if string(again) != want {
			t.Fatalf("YAML %s re-read changed the normalized floats\ngot:\n%s\nwant:\n%s", version, again, want)
		}
		assertPackedFloats(t, again)
	}

	jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	text := string(jsonOut)
	for _, key := range []string{`"1"`, `"1.0"`, `"2.5"`, `"1000.0"`, `"1.0e-07"`} {
		if !strings.Contains(text, key) {
			t.Fatalf("normalized JSON missing key %s:\n%s", key, jsonOut)
		}
	}
	if !strings.Contains(text, `"whole": 1`) {
		t.Fatalf("JSON float values should stay JSON numbers:\n%s", jsonOut)
	}
}

func TestPack_NormalizeKeepsIntAndFloatKeys(t *testing.T) {
	dir := createTestDir(t, map[string]string{"k.yml": "1: x\n1.0: y\n"})
	yamlOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(yamlOut) != "1: x\n1.0: 'y'\n" {
		t.Fatalf("normalized YAML:\n%s", yamlOut)
	}
	jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(jsonOut) != "{\n  \"1\": \"x\",\n  \"1.0\": \"y\"\n}" {
		t.Fatalf("normalized JSON:\n%s", jsonOut)
	}
}

func assertPackedFloats(t *testing.T, doc []byte) {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal(doc, &n); err != nil {
		t.Fatal(err)
	}
	root := n.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		var kv, vv any
		if err := key.Load(&kv); err != nil {
			t.Fatal(err)
		}
		if err := val.Load(&vv); err != nil {
			t.Fatal(err)
		}
		switch key.Value {
		case "1":
			switch kv.(type) {
			case int, int64, uint64:
			default:
				t.Fatalf("key 1 reparsed as %T", kv)
			}
		case "exp", "frac", "tiny", "whole":
			if _, ok := vv.(float64); !ok {
				t.Fatalf("value %q reparsed as %T, want float", val.Value, vv)
			}
			if !yaml11Float.MatchString(val.Value) {
				t.Fatalf("value %q is not a YAML 1.1 float", val.Value)
			}
		default:
			if _, ok := kv.(float64); !ok {
				t.Fatalf("key %q reparsed as %T, want float", key.Value, kv)
			}
			if !yaml11Float.MatchString(key.Value) {
				t.Fatalf("key %q is not a YAML 1.1 float", key.Value)
			}
		}
	}
}
