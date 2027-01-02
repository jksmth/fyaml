package fyaml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_PreserveRejectsDuplicateKeys(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "top-level duplicate",
			files: map[string]string{"x.yml": "a: 1\na: 2\nb: 3\n"},
			want:  `mapping key "a" already defined at line 1`,
		},
		{
			name:  "nested duplicate",
			files: map[string]string{"x.yml": "outer:\n  a: 1\n  a: 2\n"},
			want:  `mapping key "a" already defined at line 2`,
		},
		{
			name:  "same text",
			files: map[string]string{"x.yml": "1: a\n\"1\": b\n"},
			want:  `mapping key "1" already defined at line 1`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createTestDir(t, tt.files)
			for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
				_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve, Format: format})
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("preserve %s error = %v, want %q", format, err, tt.want)
				}
				_, canonErr := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModeCanonical, Format: format})
				if canonErr == nil || !strings.Contains(canonErr.Error(), tt.want) {
					t.Fatalf("canonical %s error = %v, want %q", format, canonErr, tt.want)
				}
			}
		})
	}
}

func TestPack_PreserveDuplicateKeysMatchDefaultIdentity(t *testing.T) {
	dir := createTestDir(t, map[string]string{"x.yml": "1: a\n0x1: b\n"})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatalf("1 and 0x1 should stay one key in preserve mode: %v", err)
	}
	if strings.TrimSpace(string(got)) != "1: b" {
		t.Fatalf("preserve = %q, want later value", got)
	}

	dir = createTestDir(t, map[string]string{
		"a.yml": "a: 1\n",
		"b.yml": "a: 2\n",
	})
	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "a: 2" {
		t.Fatalf("cross-file key = %q, want later file to win", got)
	}
}
