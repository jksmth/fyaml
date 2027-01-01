package fyaml

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseQuote(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Quote
		wantErr bool
	}{
		{
			name:    "empty string is rejected",
			input:   "",
			want:    "",
			wantErr: true,
		},
		{
			name:    "single is valid",
			input:   "single",
			want:    QuoteSingle,
			wantErr: false,
		},
		{
			name:    "double is valid",
			input:   "double",
			want:    QuoteDouble,
			wantErr: false,
		},
		{
			name:    "legacy is valid",
			input:   "legacy",
			want:    QuoteLegacy,
			wantErr: false,
		},
		{
			name:    "invalid value returns error",
			input:   "invalid",
			want:    "",
			wantErr: true,
		},
		{
			name:    "random value returns error",
			input:   "foo",
			want:    "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseQuote(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseQuote() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil && !errors.Is(err, ErrInvalidQuote) {
				t.Errorf("ParseQuote() error should wrap ErrInvalidQuote, got: %v", err)
			}
			if err != nil {
				if !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
					t.Errorf("ParseQuote() error should quote the value, got: %v", err)
				}
				for _, want := range []string{"single", "double", "legacy"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("ParseQuote() error should list valid values, got: %v", err)
						break
					}
				}
			}
			if got != tt.want {
				t.Errorf("ParseQuote() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseAnchorScope(t *testing.T) {
	tests := []struct {
		input   string
		want    AnchorScope
		wantErr bool
	}{
		{input: "", wantErr: true},
		{input: "document", want: AnchorsDocument},
		{input: "file", want: AnchorsFile},
		{input: "folder", want: AnchorsFolder},
		{input: "global", want: AnchorsGlobal},
		{input: "nope", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseAnchorScope(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAnchorScope(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err != nil {
				if !errors.Is(err, ErrInvalidAnchors) {
					t.Errorf("error should wrap ErrInvalidAnchors, got %v", err)
				}
				if !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
					t.Errorf("error should quote the value, got %v", err)
				}
				return
			}
			if got != tt.want {
				t.Errorf("ParseAnchorScope(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseYAMLVersion(t *testing.T) {
	tests := []struct {
		input   string
		want    YAMLVersion
		wantErr bool
	}{
		{input: "", wantErr: true},
		{input: "auto", want: YAMLVersionAuto},
		{input: "1.1", want: YAMLVersion11},
		{input: "1.2", want: YAMLVersion12},
		{input: "1.10", wantErr: true},
		{input: "YAML1.1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseYAMLVersion(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseYAMLVersion(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err != nil {
				if !errors.Is(err, ErrInvalidYAMLVersion) {
					t.Errorf("error should wrap ErrInvalidYAMLVersion, got %v", err)
				}
				if !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
					t.Errorf("error should quote the value, got %v", err)
				}
				return
			}
			if got != tt.want {
				t.Errorf("ParseYAMLVersion(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
