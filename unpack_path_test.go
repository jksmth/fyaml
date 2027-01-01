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
		{in: "groups[name]", want: "groups.[name]"},
		{in: "rules[labels.severity]", want: "rules.[labels.severity]"},
		{in: "items[]", want: "items.[]"},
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

func TestParseSplitPath_ListSegments(t *testing.T) {
	got, err := parseSplitPath("groups[name]")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].kind != segField || got[1].kind != segGroupBy || got[1].key != "name" {
		t.Fatalf("groups[name] = %#v", got)
	}
	got, err = parseSplitPath("rules[labels.severity]")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].kind != segGroupBy || got[1].key != "labels.severity" {
		t.Fatalf("rules[labels.severity] = %#v", got)
	}
	got, err = parseSplitPath("items[]")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].kind != segPositional {
		t.Fatalf("items[] = %#v", got)
	}
	got, err = parseSplitPath(`config["app.yaml"]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].kind != segField || got[1].key != "app.yaml" || !got[1].quoted {
		t.Fatalf("quoted field = %#v", got)
	}
}
