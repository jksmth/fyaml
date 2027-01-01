package fyaml

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

type warnBuf struct{ bytes.Buffer }

func (w *warnBuf) Debugf(string, ...interface{}) {}
func (w *warnBuf) Warnf(format string, args ...interface{}) {
	fmt.Fprintf(&w.Buffer, format+"\n", args...)
}

func TestPack_YAMLVersion_AutoHonoursHeader(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"legacy/config.yml": "%YAML 1.1\n---\nenabled: yes\n",
		"modern/config.yml": "enabled: yes\n",
	})
	got, err := Pack(context.Background(), PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "legacy:\n  config:\n    enabled: true\n") {
		t.Fatalf("auto should convert a %%YAML 1.1 file:\n%s", text)
	}
	if !strings.Contains(text, "modern:\n  config:\n    enabled: yes\n") {
		t.Fatalf("auto should leave a file without a 1.1 header as YAML 1.2:\n%s", text)
	}
}

func TestPack_YAMLVersion_ExplicitModes(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"legacy/config.yml": "%YAML 1.1\n---\nenabled: yes\n",
		"plain/config.yml":  "enabled: yes\n",
	})

	got11, err := Pack(context.Background(), PackOptions{Dir: dir, YAMLVersion: YAMLVersion11})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got11), "enabled: true") != 2 {
		t.Fatalf("1.1 should convert every file:\n%s", got11)
	}

	got12, err := Pack(context.Background(), PackOptions{Dir: dir, YAMLVersion: YAMLVersion12})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got12), "enabled: yes") != 2 {
		t.Fatalf("1.2 should ignore headers:\n%s", got12)
	}
}

func TestPack_JSON_BooleanKeys(t *testing.T) {
	dir := createTestDir(t, map[string]string{"b.yml": "true: t\nyes: y\n"})
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"true\": \"t\",\n  \"yes\": \"y\"\n}"; string(got) != want {
		t.Fatalf("YAML 1.2 JSON keys:\n%s", got)
	}

	yesDir := createTestDir(t, map[string]string{"b.yml": "yes: kept\n"})
	got, err = Pack(context.Background(), PackOptions{Dir: yesDir, Format: FormatJSON, YAMLVersion: YAMLVersion11})
	if err != nil {
		t.Fatal(err)
	}
	// YAML 1.1 conversion rewrites the key node to true before JSON is written.
	if want := "{\n  \"true\": \"kept\"\n}"; string(got) != want {
		t.Fatalf("YAML 1.1 JSON keys:\n%s", got)
	}

	got, err = Pack(context.Background(), PackOptions{Dir: yesDir, Format: FormatJSON, YAMLVersion: YAMLVersion11, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"true\": \"kept\"\n}"; string(got) != want {
		t.Fatalf("YAML 1.1 normalized JSON keys:\n%s", got)
	}
}

func TestPack_YAMLVersion_JSONAndNormalize(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": "%YAML 1.1\n---\nenabled: yes\nquoted: \"yes\"\n",
	})
	js, err := Pack(context.Background(), PackOptions{Dir: dir, Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `"enabled": true`) {
		t.Fatalf("JSON should emit a real boolean:\n%s", js)
	}

	norm, err := Pack(context.Background(), PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(norm), "enabled: true") {
		t.Fatalf("normalized output should write the boolean:\n%s", norm)
	}
}

func TestPack_YAMLVersion_IncludeUsesOwnHeader(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"app.yml":     "from11: !include piece11.yml\nfrom12: !include piece12.yml\n",
		"piece11.yml": "%YAML 1.1\n---\nenabled: yes\n",
		"piece12.yml": "enabled: yes\n",
	})
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Chroot: dir})
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "enabled: true") {
		t.Fatalf("included %%YAML 1.1 file should convert:\n%s", text)
	}
	if !strings.Contains(text, "enabled: yes") {
		t.Fatalf("included file without a 1.1 header should stay a string:\n%s", text)
	}
}

func TestPack_YAMLVersion_WarnsUnhonoredForms(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": "%YAML 1.1\n---\nspan: 1:20\nwhen: 2001-12-14 21:59:43.10 -5\noctal: 0755\nbinary: 0b1010\n",
	})
	var warns warnBuf
	_, err := Pack(context.Background(), PackOptions{Dir: dir, Logger: &warns})
	if err != nil {
		t.Fatal(err)
	}
	text := warns.String()
	if !strings.Contains(text, "1:20") || !strings.Contains(text, "config.yml:") {
		t.Fatalf("expected base-60 warning with file and line, got %q", text)
	}
	if !strings.Contains(text, "2001-12-14 21:59:43.10 -5") {
		t.Fatalf("expected timestamp warning, got %q", text)
	}
	if strings.Contains(text, "0755") || strings.Contains(text, "0b1010") {
		t.Fatalf("0755 and 0b1010 are already resolved; unexpected warning %q", text)
	}
}

func TestPack_YAMLVersion_RoundTrip(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": "%YAML 1.1\n---\nenabled: yes\n",
	})
	first, err := Pack(context.Background(), PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "enabled: true") {
		t.Fatalf("first pack:\n%s", first)
	}
	again := createTestDir(t, map[string]string{"packed.yml": string(first)})
	second, err := Pack(context.Background(), PackOptions{Dir: again})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(second), "enabled: true") {
		t.Fatalf("round trip lost the boolean:\n%s", second)
	}
}

func TestPack_YAMLVersion_PreserveWritesBooleans(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": "%YAML 1.1\n---\n# keep\nenabled: yes\n",
	})
	got, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModePreserve})
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "enabled: true") || !strings.Contains(text, "# keep") {
		t.Fatalf("preserve should keep comments and write the boolean:\n%s", text)
	}
	if strings.Contains(text, "%YAML") {
		t.Fatalf("packed output should not keep the header:\n%s", text)
	}
}

func TestPack_YAMLVersion_WarnsBooleanKeys(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"ci.yml": "%YAML 1.1\n---\non:\n  push: {}\nenabled: yes\n\"off\": kept\n",
	})

	cases := []struct {
		name string
		opts PackOptions
	}{
		{name: "canonical", opts: PackOptions{Dir: dir}},
		{name: "normalize", opts: PackOptions{Dir: dir, NormalizeValues: true}},
		{name: "preserve", opts: PackOptions{Dir: dir, Mode: ModePreserve}},
		{name: "json", opts: PackOptions{Dir: dir, Format: FormatJSON}},
		{name: "explicit 1.1", opts: PackOptions{Dir: dir, YAMLVersion: YAMLVersion11}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var warns warnBuf
			opts := tc.opts
			opts.Logger = &warns
			got, err := Pack(context.Background(), opts)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), "true") {
				t.Fatalf("key on should convert:\n%s", got)
			}
			text := warns.String()
			want := `key "on" at ci.yml:3:1 is read as boolean true under YAML 1.1`
			if strings.Count(text, want) != 1 {
				t.Fatalf("warnings = %q, want one %q", text, want)
			}
			if strings.Contains(text, `key "yes"`) || strings.Contains(text, `key "off"`) {
				t.Fatalf("values and quoted keys should not warn: %q", text)
			}
		})
	}

	plain := createTestDir(t, map[string]string{"ci.yml": "on:\n  push: {}\n"})
	var warns warnBuf
	if _, err := Pack(context.Background(), PackOptions{Dir: plain, Logger: &warns}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(warns.String(), "boolean") {
		t.Fatalf("auto without a 1.1 header should not warn: %q", warns.String())
	}

	var forced warnBuf
	if _, err := Pack(context.Background(), PackOptions{Dir: plain, YAMLVersion: YAMLVersion11, Logger: &forced}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(forced.String(), `key "on" at ci.yml:1:1 is read as boolean true under YAML 1.1`) {
		t.Fatalf("yaml-version 1.1 should warn: %q", forced.String())
	}

	ignored := createTestDir(t, map[string]string{"ci.yml": "%YAML 1.1\n---\non:\n  push: {}\n"})
	var twelve warnBuf
	if _, err := Pack(context.Background(), PackOptions{Dir: ignored, YAMLVersion: YAMLVersion12, Logger: &twelve}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(twelve.String(), "boolean") {
		t.Fatalf("yaml-version 1.2 should not warn: %q", twelve.String())
	}
}

func TestPack_YAMLVersion_BooleanKeyWarningOnce(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"app.yml":   "piece: !include piece.yml\nagain: !include piece.yml\nbase: &b\n  off: 1\ncopy: *b\n",
		"piece.yml": "%YAML 1.1\n---\non: true\n",
	})
	var warns warnBuf
	_, err := Pack(context.Background(), PackOptions{
		Dir:           dir,
		Chroot:        dir,
		EnableAnchors: true,
		YAMLVersion:   YAMLVersion11,
		Logger:        &warns,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := warns.String()
	if strings.Count(text, `key "on" at piece.yml:3:1 is read as boolean true under YAML 1.1`) != 1 {
		t.Fatalf("included key should warn once: %q", text)
	}
	if strings.Count(text, `key "off" at app.yml:4:3 is read as boolean false under YAML 1.1`) != 1 {
		t.Fatalf("alias should not repeat the key warning: %q", text)
	}
}

func TestPack_InvalidYAMLVersion(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "a: 1\n"})
	_, err := Pack(context.Background(), PackOptions{Dir: dir, YAMLVersion: "2.0"})
	if err == nil || !strings.Contains(err.Error(), "invalid YAML version") {
		t.Fatalf("error = %v", err)
	}
}
