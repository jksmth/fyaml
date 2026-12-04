package fyaml

import (
	"errors"
	"testing"
)

func TestParseQuotePreference(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:    "empty string defaults to legacy",
			input:   "",
			want:    "",
			wantErr: false,
		},
		{
			name:    "single is valid",
			input:   "single",
			want:    "single",
			wantErr: false,
		},
		{
			name:    "double is valid",
			input:   "double",
			want:    "double",
			wantErr: false,
		},
		{
			name:    "legacy is valid",
			input:   "legacy",
			want:    "legacy",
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
			got, err := ParseQuotePreference(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseQuotePreference() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil && !errors.Is(err, ErrInvalidQuotePreference) {
				t.Errorf("ParseQuotePreference() error should wrap ErrInvalidQuotePreference, got: %v", err)
			}
			if got != tt.want {
				t.Errorf("ParseQuotePreference() = %v, want %v", got, tt.want)
			}
		})
	}
}
