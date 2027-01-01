package fyaml

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPack_Values_Golden(t *testing.T) {
	const input = "testdata/values/input"
	for _, tt := range []struct {
		name            string
		mode            Mode
		format          Format
		normalizeValues bool
		golden          string
	}{
		{"canonical", ModeCanonical, FormatYAML, false, "expected-canonical.yml"},
		{"normalized", ModeCanonical, FormatYAML, true, "expected-normalized.yml"},
		{"preserve", ModePreserve, FormatYAML, false, "expected-preserve.yml"},
		{"json", ModeCanonical, FormatJSON, false, "expected.json"},
		{"json-normalized", ModeCanonical, FormatJSON, true, "expected.json"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/values/" + tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Pack(context.Background(), PackOptions{
				Dir:             input,
				Mode:            tt.mode,
				Format:          tt.format,
				NormalizeValues: tt.normalizeValues,
			})
			if err != nil {
				t.Fatalf("Pack() error = %v", err)
			}
			if tt.format == FormatJSON {
				want = bytes.TrimSuffix(want, []byte("\n"))
			}
			assertPack(t, string(got), string(want))
		})
	}
}

func TestPack_NormalizeValuesPreserveError(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "n: 0755\n"})
	_, err := Pack(context.Background(), PackOptions{
		Dir:             dir,
		Mode:            ModePreserve,
		NormalizeValues: true,
	})
	if err != ErrNormalizeValuesPreserve {
		t.Fatalf("error = %v, want ErrNormalizeValuesPreserve", err)
	}
}

func TestPack_KeepAsWritten_RoundTrip(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		input := filepath.Join("testdata", entry.Name(), "input")
		if _, err := os.Stat(input); err != nil {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			opts := PackOptions{Dir: input, Mode: ModeCanonical, Format: FormatYAML}
			if entry.Name() == "cross-file-anchors" || entry.Name() == "composed-anchors" {
				opts.EnableAnchors = true
			}
			first, err := Pack(context.Background(), opts)
			if err != nil {
				t.Skip("fixture is not a successful pack: ", err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "out.yml"), first, 0o644); err != nil {
				t.Fatal(err)
			}

			again, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModeCanonical, Format: FormatYAML})
			if err != nil {
				t.Fatalf("re-pack YAML: %v", err)
			}
			if string(again) != string(first) {
				t.Fatalf("kept-as-written output changed when packed again\n--- first ---\n%s--- again ---\n%s", first, again)
			}

			normOpts := PackOptions{Dir: input, Mode: ModeCanonical, Format: FormatYAML, NormalizeValues: true, EnableAnchors: opts.EnableAnchors}
			wantNorm, err := Pack(context.Background(), normOpts)
			if err != nil {
				t.Fatalf("normalize original: %v", err)
			}
			gotNorm, err := Pack(context.Background(), PackOptions{Dir: dir, Mode: ModeCanonical, Format: FormatYAML, NormalizeValues: true})
			if err != nil {
				t.Fatalf("normalize output: %v", err)
			}
			if string(gotNorm) != string(wantNorm) {
				t.Fatalf("re-parsed values differ from the input\n--- input ---\n%s--- output ---\n%s", wantNorm, gotNorm)
			}

			jsonOpts := opts
			jsonOpts.Format = FormatJSON
			wantJSON, err := Pack(context.Background(), jsonOpts)
			if err != nil {
				return // JSON cannot encode every YAML value, such as .inf
			}
			gotJSON, err := Pack(context.Background(), PackOptions{Dir: dir, Format: FormatJSON})
			if err != nil {
				t.Fatalf("JSON of output: %v", err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("JSON values changed after keeping YAML as written\n--- input ---\n%s--- output ---\n%s", wantJSON, gotJSON)
			}
		})
	}
}

func TestPack_KeepAsWritten_QuoteAndNormalize(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"a.yml":      "plain: hello\nquoted: \"hello\"\nyes: yes\n",
		"dir/no.yml": "flag: no\n",
	})

	got, err := Pack(context.Background(), PackOptions{Dir: dir, Quote: QuoteSingle})
	if err != nil {
		t.Fatal(err)
	}
	want := "dir:\n  'no':\n    flag: no\nplain: hello\nquoted: \"hello\"\nyes: yes\n"
	if string(got) != want {
		t.Fatalf("default quotes\ngot:\n%s\nwant:\n%s", got, want)
	}

	got, err = Pack(context.Background(), PackOptions{Dir: dir, Quote: QuoteSingle, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	want = "dir:\n  'no':\n    flag: 'no'\nplain: hello\nquoted: hello\n'yes': 'yes'\n"
	if string(got) != want {
		t.Fatalf("normalized quotes\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestPack_KeepAsWritten_MergeSpellingAndSort(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml":         "16: first\n9: nine\n",
		"@b.yml":         "0x10: second\n\"16\": text\n",
		"nested/one.yml": "1: first\n0x1: last\n",
	})
	got, err := Pack(context.Background(), PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	// Across files the first spelling stays and the later value wins. Inside one
	// file the later spelling wins. Keys still sort by resolved value, so 9 comes
	// before 16, and the string key "16" follows the numbers.
	for _, piece := range []string{"9: nine\n", "16: second\n", "\"16\": text\n", "nested:\n  one:\n    0x1: last\n"} {
		if !strings.Contains(string(got), piece) {
			t.Fatalf("missing %q in:\n%s", piece, got)
		}
	}
	if strings.Contains(string(got), "0x10:") {
		t.Fatalf("later spelling replaced the first file's key:\n%s", got)
	}
}

func TestPack_KeepAsWritten_InfAndMergeValue(t *testing.T) {
	dir := createTestDir(t, map[string]string{"a.yml": "inf: .inf\nmerge: <<\n"})
	got, err := Pack(context.Background(), PackOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if want := "inf: .inf\nmerge: <<\n"; string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	norm, err := Pack(context.Background(), PackOptions{Dir: dir, NormalizeValues: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "inf: .inf\nmerge: \"<<\"\n"; string(norm) != want {
		t.Fatalf("normalized got:\n%s\nwant:\n%s", norm, want)
	}
}
