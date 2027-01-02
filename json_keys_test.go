package fyaml_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_JSONKeysMatchCanonicalYAML(t *testing.T) {
	cases := []struct {
		name, src string
	}{
		{"example", "~: a\n0x10: b\n1e3: c\n.inf: d\n1.0: e\n"},
		{"int and float", "1: x\n1.0: y\n"},
		{"numbers then string", "9: a\n10: b\nb: c\n"},
	}
	for _, tt := range cases {
		for _, norm := range []bool{false, true} {
			name := tt.name + "/default"
			if norm {
				name = tt.name + "/normalize"
			}
			t.Run(name, func(t *testing.T) {
				dir := createTestDir(t, map[string]string{"k.yml": tt.src})
				yamlOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: norm})
				if err != nil {
					t.Fatal(err)
				}
				jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: norm})
				if err != nil {
					t.Fatal(err)
				}
				if tt.name == "int and float" && norm {
					if !strings.Contains(string(yamlOut), "1: x\n1.0: 'y'\n") {
						t.Fatalf("normalized YAML should keep 1 and 1.0 apart:\n%s", yamlOut)
					}
				}
				if tt.name == "example" && norm {
					if !strings.Contains(string(yamlOut), "1.0: e\n") || !strings.Contains(string(yamlOut), "1000.0: c\n") {
						t.Fatalf("normalized YAML should keep float keys as floats:\n%s", yamlOut)
					}
				}
				yamlKeys := topLevelYAMLKeys(string(yamlOut))
				jsonKeys := jsonObjectKeys(t, jsonOut)
				if strings.Join(yamlKeys, ",") != strings.Join(jsonKeys, ",") {
					t.Fatalf("JSON keys %v, canonical YAML keys %v\nYAML:\n%sJSON:\n%s", jsonKeys, yamlKeys, yamlOut, jsonOut)
				}
			})
		}
	}
}

func topLevelYAMLKeys(doc string) []string {
	var keys []string
	for _, line := range strings.Split(doc, "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, _, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		keys = append(keys, strings.Trim(key, `"'`))
	}
	return keys
}

func jsonObjectKeys(t *testing.T, doc []byte) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(doc)))
	tok, err := dec.Token()
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		t.Fatalf("JSON is not an object: %s", doc)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		key, ok := tok.(string)
		if !ok {
			t.Fatalf("JSON key is %T", tok)
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}
