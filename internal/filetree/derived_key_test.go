package filetree

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestDerivedKey(t *testing.T) {
	plain := DerivedKey("jobs", nil)
	if plain.Value != "jobs" || plain.Tag != "!!str" || plain.Style != 0 {
		t.Fatalf("plain key = %#v", plain)
	}
	quoted := DerivedKey("on", nil)
	if quoted.Value != "on" || quoted.Style != yaml.SingleQuotedStyle {
		t.Fatalf("YAML 1.1 key = %#v", quoted)
	}
	double := DerivedKey("on", &Options{QuotePreference: "double"})
	if double.Style != yaml.DoubleQuotedStyle {
		t.Fatalf("double-quoted key style = %v", double.Style)
	}
}

func TestDuplicateKey(t *testing.T) {
	tests := []struct {
		name      string
		doc       string
		wantKey   string
		wantFirst string
	}{
		{name: "none", doc: "a: 1\nb: 2\n"},
		{name: "same text", doc: "a: 1\na: 2\n", wantKey: "a", wantFirst: "a"},
		{name: "same integer", doc: "1: x\n0x1: y\n", wantKey: "0x1", wantFirst: "1"},
		{name: "same text form", doc: "1: x\n\"1\": y\n", wantKey: "1", wantFirst: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var n yaml.Node
			if err := yaml.Unmarshal([]byte(tt.doc), &n); err != nil {
				t.Fatal(err)
			}
			key, first := DuplicateKey(&n)
			if tt.wantKey == "" {
				if key != nil || first != nil {
					t.Fatalf("DuplicateKey = %v, %v, want nil", key, first)
				}
				return
			}
			if key == nil || first == nil || key.Value != tt.wantKey || first.Value != tt.wantFirst {
				t.Fatalf("DuplicateKey = %v, %v, want %q and %q", key, first, tt.wantKey, tt.wantFirst)
			}
		})
	}
}
