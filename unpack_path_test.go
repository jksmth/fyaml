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
	}{
		{in: "jobs", want: "jobs"},
		{in: "jobs.*", want: "jobs.*"},
		{in: "services.*.environment", want: "services.*.environment"},
		{in: `config["app.yaml"]`, want: `config."app.yaml"`},
		{in: `["app.yaml"]`, want: `"app.yaml"`},
		{in: "groups[name]", wantErr: ErrListSplitUnsupported},
		{in: "rules[labels.severity]", wantErr: ErrListSplitUnsupported},
		{in: "items[]", wantErr: ErrListSplitUnsupported},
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
		})
	}
}
