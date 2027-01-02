package fyaml_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jksmth/fyaml/v2"
	"go.yaml.in/yaml/v4"
)

func TestPack_PreserveKeysByTypeAndValue(t *testing.T) {
	tests := []struct {
		name          string
		files         map[string]string
		yamlVersion   fyaml.YAMLVersion
		wantPreserve  string
		wantCanonical string
		skipRepack    bool
	}{
		{
			name: "int and quoted string stay apart",
			files: map[string]string{
				"a.yml": "1: one\n",
				"b.yml": "\"1\": quoted\n",
			},
			wantPreserve:  "1: one\n\"1\": quoted\n",
			wantCanonical: "1: one\n\"1\": quoted\n",
			skipRepack:    true, // canonical rejects 1 and "1" in one file
		},
		{
			name: "decimal and hex ints are one key",
			files: map[string]string{
				"a.yml": "1: one\n",
				"b.yml": "0x1: hex\n",
			},
			wantPreserve:  "1: hex\n",
			wantCanonical: "1: hex\n",
		},
		{
			name: "hex spelling stays when it is written first",
			files: map[string]string{
				"a.yml": "0x1: hex\n",
				"b.yml": "1: one\n",
			},
			wantPreserve:  "0x1: one\n",
			wantCanonical: "0x1: one\n",
		},
		{
			name: "yes and true are one key under YAML 1.1",
			files: map[string]string{
				"a.yml": "yes: from-yes\n",
				"b.yml": "true: from-true\n",
			},
			yamlVersion:   fyaml.YAMLVersion11,
			wantPreserve:  "true: from-true\n",
			wantCanonical: "true: from-true\n",
		},
		{
			name: "yes and true stay apart under YAML 1.2",
			files: map[string]string{
				"a.yml": "yes: from-yes\n",
				"b.yml": "true: from-true\n",
			},
			yamlVersion:   fyaml.YAMLVersion12,
			wantPreserve:  "yes: from-yes\ntrue: from-true\n",
			wantCanonical: "true: from-true\nyes: from-yes\n",
		},
		{
			name: "int and float stay apart",
			files: map[string]string{
				"a.yml": "1: int\n",
				"b.yml": "1.0: float\n",
			},
			wantPreserve:  "1: int\n1.0: float\n",
			wantCanonical: "1: int\n1.0: float\n",
		},
		{
			name: "custom tag does not make another key",
			files: map[string]string{
				"a.yml": "!x a: tagged\n",
				"b.yml": "a: plain\n",
			},
			wantPreserve:  "!x a: plain\n",
			wantCanonical: "!x a: plain\n",
		},
		{
			name: "documents in one file use the same key identity",
			files: map[string]string{
				"a.yml": "1: one\n---\n\"1\": quoted\n",
			},
			wantPreserve:  "1: one\n\"1\": quoted\n",
			wantCanonical: "1: one\n\"1\": quoted\n",
			skipRepack:    true, // canonical rejects 1 and "1" in one file
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			preserve, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:         dir,
				Mode:        fyaml.ModePreserve,
				YAMLVersion: tt.yamlVersion,
			})
			if err != nil {
				t.Fatalf("preserve pack: %v", err)
			}
			assertPack(t, string(preserve), tt.wantPreserve)

			canonical, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
				Dir:         dir,
				Mode:        fyaml.ModeCanonical,
				YAMLVersion: tt.yamlVersion,
			})
			if err != nil {
				t.Fatalf("canonical pack: %v", err)
			}
			assertPack(t, string(canonical), tt.wantCanonical)
			assertSameResolvedMap(t, string(preserve), string(canonical))
			if !tt.skipRepack {
				assertPack(t, packResolvedPreserve(t, string(preserve)), string(canonical))
			}
		})
	}
}

func assertSameResolvedMap(t *testing.T, preserve, canonical string) {
	t.Helper()
	got := topLevelResolved(t, preserve)
	want := topLevelResolved(t, canonical)
	if len(got) != len(want) {
		t.Fatalf("preserve resolved keys %v, canonical %v", keysOf(got), keysOf(want))
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("preserve resolved %q = %q, canonical %q\npreserve:\n%s\ncanonical:\n%s", key, got[key], value, preserve, canonical)
		}
	}
}

func topLevelResolved(t *testing.T, doc string) map[string]string {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(doc), &n); err != nil {
		t.Fatalf("load YAML: %v\n%s", err, doc)
	}
	if len(n.Content) == 0 || n.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("expected a mapping:\n%s", doc)
	}
	out := map[string]string{}
	m := n.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		out[key.ShortTag()+"\x00"+resolvedKeyText(key)] = val.ShortTag() + "\x00" + val.Value
	}
	return out
}

func resolvedKeyText(key *yaml.Node) string {
	var v any
	if err := key.Load(&v); err != nil {
		return key.Value
	}
	return fmt.Sprintf("%T:%v", v, v)
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func TestPack_JSONIntAndStringKeysStillError(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"a.yml": "1: one\n",
		"b.yml": "\"1\": quoted\n",
	})
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON})
	if err == nil {
		t.Fatal("canonical JSON should still reject keys 1 and \"1\"")
	}
}
