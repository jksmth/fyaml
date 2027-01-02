package fyaml_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
	"go.yaml.in/yaml/v4"
)

func TestPack_YAMLVersion_AutoHonoursHeader(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"legacy/config.yml": "%YAML 1.1\n---\nenabled: yes\n",
		"modern/config.yml": "enabled: yes\n",
	})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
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

	got11, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, YAMLVersion: fyaml.YAMLVersion11})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got11), "enabled: true") != 2 {
		t.Fatalf("1.1 should convert every file:\n%s", got11)
	}

	got12, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, YAMLVersion: fyaml.YAMLVersion12})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got12), "enabled: yes") != 2 {
		t.Fatalf("1.2 should ignore headers:\n%s", got12)
	}
}

func TestPack_JSON_BooleanKeys(t *testing.T) {
	dir := createTestDir(t, map[string]string{"b.yml": "true: t\nyes: y\n"})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"true\": \"t\",\n  \"yes\": \"y\"\n}"; string(got) != want {
		t.Fatalf("YAML 1.2 JSON keys:\n%s", got)
	}

	yesDir := createTestDir(t, map[string]string{"b.yml": "yes: kept\n"})
	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: yesDir, Format: fyaml.FormatJSON, YAMLVersion: fyaml.YAMLVersion11})
	if err != nil {
		t.Fatal(err)
	}
	// YAML 1.1 conversion rewrites the key node to true before JSON is written.
	if want := "{\n  \"true\": \"kept\"\n}"; string(got) != want {
		t.Fatalf("YAML 1.1 JSON keys:\n%s", got)
	}

	got, err = fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: yesDir, Format: fyaml.FormatJSON, YAMLVersion: fyaml.YAMLVersion11, NormalizeValues: true})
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
	js, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `"enabled": true`) {
		t.Fatalf("JSON should emit a real boolean:\n%s", js)
	}

	norm, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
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
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Chroot: dir})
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
	var warns testLogger
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Logger: &warns})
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
	// Debug lines include the temp dir, whose random suffix can contain these digits.
	warned := strings.ReplaceAll(text, dir, "")
	if strings.Contains(warned, "0755") || strings.Contains(warned, "0b1010") {
		t.Fatalf("0755 and 0b1010 are already resolved; unexpected warning %q", text)
	}
}

func TestPack_YAMLVersion_RoundTrip(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"config.yml": "%YAML 1.1\n---\nenabled: yes\n",
	})
	first, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "enabled: true") {
		t.Fatalf("first pack:\n%s", first)
	}
	again := createTestDir(t, map[string]string{"packed.yml": string(first)})
	second, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: again})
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
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve})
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
		opts fyaml.PackOptions
	}{
		{name: "canonical", opts: fyaml.PackOptions{Dir: dir}},
		{name: "normalize", opts: fyaml.PackOptions{Dir: dir, NormalizeValues: true}},
		{name: "preserve", opts: fyaml.PackOptions{Dir: dir, Mode: fyaml.ModePreserve}},
		{name: "json", opts: fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON}},
		{name: "explicit 1.1", opts: fyaml.PackOptions{Dir: dir, YAMLVersion: fyaml.YAMLVersion11}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var warns testLogger
			opts := tc.opts
			opts.Logger = &warns
			got, err := fyaml.Pack(context.Background(), opts)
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
	var warns testLogger
	if _, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: plain, Logger: &warns}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(warns.String(), "boolean") {
		t.Fatalf("auto without a 1.1 header should not warn: %q", warns.String())
	}

	var forced testLogger
	if _, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: plain, YAMLVersion: fyaml.YAMLVersion11, Logger: &forced}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(forced.String(), `key "on" at ci.yml:1:1 is read as boolean true under YAML 1.1`) {
		t.Fatalf("yaml-version 1.1 should warn: %q", forced.String())
	}

	ignored := createTestDir(t, map[string]string{"ci.yml": "%YAML 1.1\n---\non:\n  push: {}\n"})
	var twelve testLogger
	if _, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: ignored, YAMLVersion: fyaml.YAMLVersion12, Logger: &twelve}); err != nil {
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
	var warns testLogger
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
		Dir:         dir,
		Chroot:      dir,
		Anchors:     fyaml.AnchorsGlobal,
		YAMLVersion: fyaml.YAMLVersion11,
		Logger:      &warns,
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
	_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, YAMLVersion: "2.0"})
	if err == nil || !strings.Contains(err.Error(), "invalid YAML version") {
		t.Fatalf("error = %v", err)
	}
}

const yaml12Doc = "%YAML 1.2\n---\nname: svc\nport: 80\n"
const yaml12Want = "name: svc\nport: 80\n"

func TestPack_YAML12Directive(t *testing.T) {
	for _, mode := range []fyaml.Mode{fyaml.ModePreserve, fyaml.ModeCanonical} {
		t.Run(string(mode), func(t *testing.T) {
			dir := createTestDir(t, map[string]string{"svc.yml": yaml12Doc})
			got, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, mode, fyaml.MergeShallow))
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if string(got) != yaml12Want {
				t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
			}
		})
	}
}

func TestPack_YAML12Directive_Anchors(t *testing.T) {
	files := map[string]string{
		"defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
		"svc.yml":  "%YAML 1.2\n---\nname: svc\ncfg: *shared\n",
	}
	for _, mode := range []fyaml.Mode{fyaml.ModePreserve, fyaml.ModeCanonical} {
		t.Run(string(mode), func(t *testing.T) {
			dir := createTestDir(t, files)
			opts := testOpts(dir, fyaml.FormatYAML, false, false, mode, fyaml.MergeShallow)
			opts.Anchors = fyaml.AnchorsGlobal
			got, err := fyaml.Pack(context.Background(), opts)
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			out := string(got)
			if !strings.Contains(out, "name: svc") || !strings.Contains(out, "timeout: 30") {
				t.Fatalf("output = %s", out)
			}
		})
	}
}

func TestPack_YAML12Directive_Includes(t *testing.T) {
	t.Run("unmarshal path", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"pack/svc.yml": "%YAML 1.2\n---\nname: svc\nextra: !include ../piece.yml\n",
			"piece.yml":    "%YAML 1.2\n---\nport: 80\n",
		})
		opts := testOpts(filepath.Join(root, "pack"), fyaml.FormatYAML, true, false, fyaml.ModeCanonical, fyaml.MergeShallow)
		opts.Chroot = root
		got, err := fyaml.Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		want := "extra:\n  port: 80\nname: svc\n"
		if string(got) != want {
			t.Fatalf("output =\n%q\nwant\n%q", got, want)
		}
	})

	t.Run("load path with anchors", func(t *testing.T) {
		root := createTestDir(t, map[string]string{
			"pack/defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
			"pack/svc.yml":  "%YAML 1.2\n---\nname: svc\nextra: !include ../piece.yml\n",
			"piece.yml":     "%YAML 1.2\n---\nvalue: *shared\n",
		})
		opts := testOpts(filepath.Join(root, "pack"), fyaml.FormatYAML, true, false, fyaml.ModeCanonical, fyaml.MergeShallow)
		opts.Chroot = root
		opts.Anchors = fyaml.AnchorsGlobal
		got, err := fyaml.Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "name: svc") || !strings.Contains(out, "timeout: 30") {
			t.Fatalf("output = %s", out)
		}
	})
}

func TestPack_YAML12Directive_Shapes(t *testing.T) {
	t.Run("tag comment and preserve header", func(t *testing.T) {
		body := "# header\n\n%TAG !e! tag:example.com,2000:app/\n%YAML 1.2\n---\nname: svc\nport: 80\n"
		dir := createTestDir(t, map[string]string{"svc.yml": body})
		got, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		out := string(got)
		if !strings.Contains(out, "# header") || !strings.Contains(out, "name: svc") || !strings.Contains(out, "port: 80") {
			t.Fatalf("output = %s", out)
		}
	})

	t.Run("later document", func(t *testing.T) {
		body := "%YAML 1.2\n---\nname: svc\n...\n# later\n%YAML 1.2\n---\nport: 80\n"
		dir := createTestDir(t, map[string]string{"svc.yml": body})
		got, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("1.1 matches a file without the directive", func(t *testing.T) {
		plain := createTestDir(t, map[string]string{"svc.yml": "name: svc\nport: 80\n"})
		with := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.1\n---\nname: svc\nport: 80\n"})
		var buf bytes.Buffer
		opts := testOpts(with, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
		opts.Logger = fyaml.NewLogger(&buf, true)
		gotPlain, err := fyaml.Pack(context.Background(), testOpts(plain, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		gotWith, err := fyaml.Pack(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPlain, gotWith) {
			t.Fatalf("1.1 output changed\nplain %q\nwith %q", gotPlain, gotWith)
		}
		if strings.Contains(buf.String(), "%YAML") {
			t.Fatalf("1.1 should not log a directive line, got %s", buf.String())
		}
	})

	t.Run("crlf", func(t *testing.T) {
		dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\r\n---\r\nname: svc\r\nport: 80\r\n"})
		got, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("bom", func(t *testing.T) {
		dir := createTestDir(t, map[string]string{"svc.yml": "\uFEFF%YAML 1.2\n---\nname: svc\nport: 80\n"})
		got, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
		if err != nil {
			t.Fatalf("Pack() error = %v", err)
		}
		if string(got) != yaml12Want {
			t.Fatalf("output =\n%q\nwant\n%q", got, yaml12Want)
		}
	})

	t.Run("scalar and block text stay", func(t *testing.T) {
		inner := "note: |\n  %YAML 1.2\nquote: \"%YAML 1.2\"\nname: svc\n"
		plain := createTestDir(t, map[string]string{"svc.yml": inner})
		with := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\n---\n" + inner})
		gotPlain, err := fyaml.Pack(context.Background(), testOpts(plain, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		gotWith, err := fyaml.Pack(context.Background(), testOpts(with, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPlain, gotWith) {
			t.Fatalf("directive changed scalar output\nplain %q\nwith %q", gotPlain, gotWith)
		}
		if !strings.Contains(string(gotWith), "%YAML 1.2") {
			t.Fatalf("scalar text dropped: %s", gotWith)
		}
	})
}

func TestPack_YAML13PacksQuietly(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.3\n---\nname: svc\nport: 80\n"})
	var buf bytes.Buffer
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Logger = fyaml.NewLogger(&buf, false)
	got, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if string(got) != yaml12Want {
		t.Fatalf("output =\n%q", got)
	}
	if buf.Len() != 0 {
		t.Fatalf("log = %s", buf.String())
	}
}

func TestPack_YAML12Debug(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": yaml12Doc})
	var buf bytes.Buffer
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Logger = fyaml.NewLogger(&buf, true)
	if _, err := fyaml.Pack(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	log := buf.String()
	if strings.Count(log, "declares %YAML 1.2") != 1 || !strings.Contains(log, "[DEBUG]") || strings.Contains(log, "[WARN]") {
		t.Fatalf("log = %s", log)
	}

	buf.Reset()
	opts.Logger = fyaml.NewLogger(&buf, false)
	if _, err := fyaml.Pack(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Fatalf("quiet log = %s", buf.String())
	}
}

func TestPack_YAML20Error(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 2.0\n---\nname: svc\nport: 80\n"})
	_, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow))
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "svc.yml") || !strings.Contains(msg, "incompatible YAML document") {
		t.Fatalf("error = %s", msg)
	}
}

func TestPack_YAML12KeepsErrorLine(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.2\n---\nname: svc\nport: [\n"})
	_, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "svc.yml:5:1") {
		t.Fatalf("error = %s", err)
	}
}

func TestPack_YAML12DuplicateStillErrors(t *testing.T) {
	dir := createTestDir(t, map[string]string{"svc.yml": "%YAML 1.1\n%YAML 1.1\n---\nname: svc\n"})
	_, err := fyaml.Pack(context.Background(), testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow))
	if err == nil || !strings.Contains(err.Error(), "duplicate %YAML directive") {
		t.Fatalf("error = %v", err)
	}
}

func TestPack_YAML12AnchorIndex(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"defs.yml": "%YAML 1.2\n---\nshared: &shared\n  timeout: 30\n",
		"app.yml":  "got: *shared\n",
	})
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Anchors = fyaml.AnchorsDocument
	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "defined in defs.yml") {
		t.Fatalf("error = %v", err)
	}
}

func TestPack_YAML13IncludedFilePacks(t *testing.T) {
	root := createTestDir(t, map[string]string{
		"pack/svc.yml": "name: svc\nextra: !include ../piece.yml\n",
		"piece.yml":    "%YAML 1.3\n---\nport: 80\n",
	})
	opts := testOpts(filepath.Join(root, "pack"), fyaml.FormatYAML, true, false, fyaml.ModeCanonical, fyaml.MergeShallow)
	opts.Chroot = root
	got, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if !strings.Contains(string(got), "port: 80") {
		t.Fatalf("output = %s", got)
	}
}

// yaml11Float is the YAML 1.1 float production: a decimal float must contain a dot.
var yaml11Float = regexp.MustCompile(`^[-+]?(\.inf|\.nan|([0-9][0-9_]*)?\.[0-9_]*([eE][-+][0-9]+)?)$`)

func TestPack_NormalizedFloatsReparseAsFloats(t *testing.T) {
	src := "whole: 1.0\nexp: 1e3\ntiny: 1e-7\nfrac: 2.5\n" +
		"1.0: a\n1e3: b\n1e-7: c\n2.5: d\n1: e\n"
	dir := createTestDir(t, map[string]string{"n.yml": src})
	packed, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "1.0e-07: c\n1: e\n1.0: a\n2.5: d\n1000.0: b\n" +
		"exp: 1000.0\nfrac: 2.5\ntiny: 1.0e-07\nwhole: 1.0\n"
	if string(packed) != want {
		t.Fatalf("normalized YAML:\n%s\nwant:\n%s", packed, want)
	}

	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "out.yml"), packed, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, version := range []fyaml.YAMLVersion{fyaml.YAMLVersion12, fyaml.YAMLVersion11} {
		again, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
			Dir: out, NormalizeValues: true, YAMLVersion: version,
		})
		if err != nil {
			t.Fatalf("re-pack as YAML %s: %v", version, err)
		}
		if string(again) != want {
			t.Fatalf("YAML %s re-read changed the normalized floats\ngot:\n%s\nwant:\n%s", version, again, want)
		}
		assertPackedFloats(t, again)
	}

	jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	text := string(jsonOut)
	for _, key := range []string{`"1"`, `"1.0"`, `"2.5"`, `"1000.0"`, `"1.0e-07"`} {
		if !strings.Contains(text, key) {
			t.Fatalf("normalized JSON missing key %s:\n%s", key, jsonOut)
		}
	}
	if !strings.Contains(text, `"whole": 1`) {
		t.Fatalf("JSON float values should stay JSON numbers:\n%s", jsonOut)
	}
}

func TestPack_NormalizeKeepsIntAndFloatKeys(t *testing.T) {
	dir := createTestDir(t, map[string]string{"k.yml": "1: x\n1.0: y\n"})
	yamlOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(yamlOut) != "1: x\n1.0: 'y'\n" {
		t.Fatalf("normalized YAML:\n%s", yamlOut)
	}
	jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if string(jsonOut) != "{\n  \"1\": \"x\",\n  \"1.0\": \"y\"\n}" {
		t.Fatalf("normalized JSON:\n%s", jsonOut)
	}
}

func assertPackedFloats(t *testing.T, doc []byte) {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal(doc, &n); err != nil {
		t.Fatal(err)
	}
	root := n.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		var kv, vv any
		if err := key.Load(&kv); err != nil {
			t.Fatal(err)
		}
		if err := val.Load(&vv); err != nil {
			t.Fatal(err)
		}
		switch key.Value {
		case "1":
			switch kv.(type) {
			case int, int64, uint64:
			default:
				t.Fatalf("key 1 reparsed as %T", kv)
			}
		case "exp", "frac", "tiny", "whole":
			if _, ok := vv.(float64); !ok {
				t.Fatalf("value %q reparsed as %T, want float", val.Value, vv)
			}
			if !yaml11Float.MatchString(val.Value) {
				t.Fatalf("value %q is not a YAML 1.1 float", val.Value)
			}
		default:
			if _, ok := kv.(float64); !ok {
				t.Fatalf("key %q reparsed as %T, want float", key.Value, kv)
			}
			if !yaml11Float.MatchString(key.Value) {
				t.Fatalf("key %q is not a YAML 1.1 float", key.Value)
			}
		}
	}
}
