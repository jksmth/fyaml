package fyaml

import (
	"errors"
	"testing"
)

func TestParseSplitPath(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr error
		kind    splitSegKind
		key     string
		quoted  bool
	}{
		{in: "jobs", want: "jobs", kind: segField, key: "jobs"},
		{in: "jobs.*", want: "jobs.*"},
		{in: "services.*.environment", want: "services.*.environment"},
		{in: `config["app.yaml"]`, want: `config."app.yaml"`, kind: segField, key: "app.yaml", quoted: true},
		{in: `["app.yaml"]`, want: `"app.yaml"`},
		{in: "groups[name]", want: "groups.[name]", kind: segGroupBy, key: "name"},
		{in: "rules[labels.severity]", want: "rules.[labels.severity]", kind: segGroupBy, key: "labels.severity"},
		{in: "items[]", want: "items.[]", kind: segPositional},
		{in: "", wantErr: ErrInvalidSplitPath},
		{in: "jobs.", wantErr: ErrInvalidSplitPath},
		{in: ".jobs", wantErr: ErrInvalidSplitPath},
		{in: "jobs.**", wantErr: ErrInvalidSplitPath},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseSplitPath(tt.in)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSplitPath(%q): %v", tt.in, err)
			}
			if formatSplitPath(got) != tt.want {
				t.Errorf("path = %q, want %q", formatSplitPath(got), tt.want)
			}
			if tt.kind == 0 && tt.key == "" && !tt.quoted {
				return
			}
			last := got[len(got)-1]
			if last.kind != tt.kind || last.key != tt.key || last.quoted != tt.quoted {
				t.Errorf("last segment = %#v", last)
			}
		})
	}
}
