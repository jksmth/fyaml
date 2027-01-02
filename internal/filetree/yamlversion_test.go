package filetree

import "testing"

func TestDocumentVersions(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "no header", in: "enabled: yes\n", want: []string{""}},
		{name: "1.1", in: "%YAML 1.1\n---\nenabled: yes\n", want: []string{"1.1"}},
		{name: "1.2", in: "%YAML 1.2\n---\nenabled: yes\n", want: []string{"1.2"}},
		{name: "two docs", in: "%YAML 1.1\n---\na: 1\n...\n%YAML 1.2\n---\nb: 2\n", want: []string{"1.1", "1.2"}},
		{name: "comment", in: "%YAML 1.1 # legacy\n---\na: 1\n", want: []string{"1.1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DocumentVersions([]byte(tt.in))
			if len(got) != len(tt.want) {
				t.Fatalf("DocumentVersions() = %#v, want %#v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("DocumentVersions() = %#v, want %#v", got, tt.want)
				}
			}
		})
	}
}

func TestYAML11PlainKeyChanges(t *testing.T) {
	// Kept as a check of the quoting rule DerivedKey uses.
	tests := []struct {
		in   string
		want bool
	}{
		{in: "on", want: true},
		{in: "yes", want: true},
		{in: "1:20", want: true},
		{in: "0:30", want: true},
		{in: "0:30.5", want: true},
		{in: "ok", want: false},
		{in: "12", want: false},
	}
	for _, tt := range tests {
		if got := yaml11PlainKeyChanges(tt.in); got != tt.want {
			t.Errorf("yaml11PlainKeyChanges(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestYAML11Unhonored(t *testing.T) {
	if yaml11Unhonored("1:20") == "" {
		t.Fatal("1:20 should be unhonored")
	}
	if yaml11Unhonored("0755") != "" || yaml11Unhonored("0b1010") != "" {
		t.Fatal("octal and binary are already resolved")
	}
	if yaml11Unhonored("yes") != "" {
		t.Fatal("yes is converted, not warned")
	}
}
