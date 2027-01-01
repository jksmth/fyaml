package filetree

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestHasInclude(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want bool
	}{
		{name: "plain", doc: "a: 1\n", want: false},
		{name: "include tag", doc: "a: !include other.yml\n", want: true},
		{name: "include-text tag", doc: "a: !include-text other.yml\n", want: true},
		{name: "directive", doc: "a: <<include(other.yml)>>\n", want: true},
		{name: "nested directive", doc: "a:\n  b: <<include(other.yml)>>\n", want: true},
		{name: "nil", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var n yaml.Node
			if tt.doc != "" {
				if err := yaml.Unmarshal([]byte(tt.doc), &n); err != nil {
					t.Fatal(err)
				}
			}
			var node *yaml.Node
			if tt.doc != "" {
				node = &n
				if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
					node = n.Content[0]
				}
			}
			if got := HasInclude(node); got != tt.want {
				t.Fatalf("HasInclude = %v, want %v", got, tt.want)
			}
		})
	}
}
