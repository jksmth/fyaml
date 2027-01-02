package fyaml_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestParseQuote(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    fyaml.Quote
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
			want:    fyaml.QuoteSingle,
			wantErr: false,
		},
		{
			name:    "double is valid",
			input:   "double",
			want:    fyaml.QuoteDouble,
			wantErr: false,
		},
		{
			name:    "legacy is valid",
			input:   "legacy",
			want:    fyaml.QuoteLegacy,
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
			got, err := fyaml.ParseQuote(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseQuote() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil && !errors.Is(err, fyaml.ErrInvalidQuote) {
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
		want    fyaml.AnchorScope
		wantErr bool
	}{
		{input: "", wantErr: true},
		{input: "document", want: fyaml.AnchorsDocument},
		{input: "file", want: fyaml.AnchorsFile},
		{input: "folder", want: fyaml.AnchorsFolder},
		{input: "global", want: fyaml.AnchorsGlobal},
		{input: "nope", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := fyaml.ParseAnchorScope(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAnchorScope(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err != nil {
				if !errors.Is(err, fyaml.ErrInvalidAnchors) {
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
		want    fyaml.YAMLVersion
		wantErr bool
	}{
		{input: "", wantErr: true},
		{input: "auto", want: fyaml.YAMLVersionAuto},
		{input: "1.1", want: fyaml.YAMLVersion11},
		{input: "1.2", want: fyaml.YAMLVersion12},
		{input: "1.10", wantErr: true},
		{input: "YAML1.1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := fyaml.ParseYAMLVersion(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseYAMLVersion(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err != nil {
				if !errors.Is(err, fyaml.ErrInvalidYAMLVersion) {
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

func TestParseFormat(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    fyaml.Format
		wantErr bool
		errType error
	}{
		{"yaml", "yaml", fyaml.FormatYAML, false, nil},
		{"json", "json", fyaml.FormatJSON, false, nil},
		{"invalid", "invalid", "", true, fyaml.ErrInvalidFormat},
		{"empty", "", "", true, fyaml.ErrInvalidFormat},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fyaml.ParseFormat(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseFormat() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseFormat() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseFormat() error = %v, want %v", err, tt.errType)
			}
			if tt.wantErr && err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
				t.Errorf("ParseFormat() error should quote the value, got: %v", err)
			}
		})
	}
}

func TestParseMode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    fyaml.Mode
		wantErr bool
		errType error
	}{
		{"canonical", "canonical", fyaml.ModeCanonical, false, nil},
		{"preserve", "preserve", fyaml.ModePreserve, false, nil},
		{"invalid", "invalid", "", true, fyaml.ErrInvalidMode},
		{"empty", "", "", true, fyaml.ErrInvalidMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fyaml.ParseMode(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseMode() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseMode() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseMode() error = %v, want %v", err, tt.errType)
			}
			if tt.wantErr && err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
				t.Errorf("ParseMode() error should quote the value, got: %v", err)
			}
		})
	}
}

func TestParseMergeStrategy(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    fyaml.MergeStrategy
		wantErr bool
		errType error
	}{
		{"shallow", "shallow", fyaml.MergeShallow, false, nil},
		{"deep", "deep", fyaml.MergeDeep, false, nil},
		{"invalid", "invalid", "", true, fyaml.ErrInvalidMergeStrategy},
		{"empty", "", "", true, fyaml.ErrInvalidMergeStrategy},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fyaml.ParseMergeStrategy(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseMergeStrategy() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseMergeStrategy() = %v, want %v", got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, tt.errType) {
				t.Errorf("ParseMergeStrategy() error = %v, want %v", err, tt.errType)
			}
			if tt.wantErr && err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.input)) {
				t.Errorf("ParseMergeStrategy() error should quote the value, got: %v", err)
			}
		})
	}
}
