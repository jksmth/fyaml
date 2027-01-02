package fyaml_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func packFiles(t *testing.T, files map[string]string, format fyaml.Format, mode fyaml.Mode, merge fyaml.MergeStrategy, includes, anchors bool) string {
	t.Helper()
	dir := createTestDir(t, files)
	opts := testOpts(dir, format, includes, false, mode, merge)
	if anchors {
		opts.Anchors = fyaml.AnchorsGlobal
	} else {
		opts.Anchors = fyaml.AnchorsDocument
	}
	result, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if bytes.Contains(result, []byte{0}) || strings.Contains(string(result), "fyaml-binary") {
		t.Fatalf("binary placeholder leaked into output:\n%q", result)
	}
	return string(result)
}

func assertPack(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("output mismatch\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func TestPack_BinaryRepros(t *testing.T) {
	cases := []struct {
		name string
		src  string
		yaml string
		json string
	}{
		{
			name: "non-utf8",
			src:  "blob: !!binary gIGC\n",
			yaml: "blob: !!binary gIGC\n",
			json: "{\n  \"blob\": \"gIGC\"\n}",
		},
		{
			name: "utf8",
			src:  "blob: !!binary aGVsbG8=\n",
			yaml: "blob: !!binary aGVsbG8=\n",
			json: "{\n  \"blob\": \"aGVsbG8=\"\n}",
		},
	}
	modes := []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve}
	for _, tc := range cases {
		for _, mode := range modes {
			t.Run(tc.name+"/"+string(mode)+"/yaml", func(t *testing.T) {
				got := packFiles(t, map[string]string{"data.yml": tc.src}, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false)
				assertPack(t, got, tc.yaml)
			})
			t.Run(tc.name+"/"+string(mode)+"/json", func(t *testing.T) {
				got := packFiles(t, map[string]string{"data.yml": tc.src}, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false)
				assertPack(t, got, tc.json)
			})
		}
	}
}

func TestPack_Binary_NestedSequenceAndSiblings(t *testing.T) {
	src := "" +
		"raw: !!binary gIGC\n" +
		"text: !!binary aGVsbG8=\n" +
		"name: hello\n" +
		"count: 2\n" +
		"enabled: true\n" +
		"empty:\n" +
		"nested:\n" +
		"  blob: !!binary gIGC\n" +
		"items:\n" +
		"  - !!binary aGVsbG8=\n" +
		"  - 1\n" +
		"  - !!binary gIGC\n"
	// `empty:` is a null value. Canonical sorts keys.
	yamlWant := "" +
		"count: 2\n" +
		"empty:\n" +
		"enabled: true\n" +
		"items:\n" +
		"- !!binary aGVsbG8=\n" +
		"- 1\n" +
		"- !!binary gIGC\n" +
		"name: hello\n" +
		"nested:\n" +
		"  blob: !!binary gIGC\n" +
		"raw: !!binary gIGC\n" +
		"text: !!binary aGVsbG8=\n"
	jsonWant := `{
  "count": 2,
  "empty": null,
  "enabled": true,
  "items": [
    "aGVsbG8=",
    1,
    "gIGC"
  ],
  "name": "hello",
  "nested": {
    "blob": "gIGC"
  },
  "raw": "gIGC",
  "text": "aGVsbG8="
}`
	files := map[string]string{"data.yml": src}
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		t.Run(string(mode)+"/yaml", func(t *testing.T) {
			// Preserve keeps authored order and the empty key's style.
			if mode == fyaml.ModePreserve {
				got := packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false)
				for _, piece := range []string{"!!binary gIGC", "!!binary aGVsbG8=", "name: hello", "count: 2", "enabled: true"} {
					if !strings.Contains(got, piece) {
						t.Fatalf("preserve YAML missing %q\n%s", piece, got)
					}
				}
				if strings.Contains(got, "hello: ") || strings.Contains(got, "\ufffd") {
					t.Fatalf("binary was decoded:\n%s", got)
				}
				return
			}
			assertPack(t, packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false), yamlWant)
		})
		t.Run(string(mode)+"/json", func(t *testing.T) {
			assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), jsonWant)
		})
	}
}

func TestPack_Binary_BlockScalar(t *testing.T) {
	files := map[string]string{"data.yml": "wrapped: !!binary |-\n  aGVs\n  bG8=\n"}
	yamlWant := "wrapped: !!binary |-\n  aGVs\n  bG8=\n"
	jsonWant := "{\n  \"wrapped\": \"aGVsbG8=\"\n}"
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false), yamlWant)
		assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), jsonWant)
	}

	clipped := map[string]string{"data.yml": "wrapped: !!binary |\n  aGVs\n  bG8=\n"}
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got := packFiles(t, clipped, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false)
		if !strings.Contains(got, "!!binary |") || !strings.Contains(got, "aGVs") || !strings.Contains(got, "bG8=") {
			t.Fatalf("literal binary not passed through:\n%s", got)
		}
		assertPack(t, packFiles(t, clipped, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), jsonWant)
	}
}

func TestPack_Binary_LongTagQuotedEmptyAndInvalid(t *testing.T) {
	longFiles := map[string]string{"data.yml": "blob: !<tag:yaml.org,2002:binary> gIGC\n"}
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, longFiles, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false), "blob: !!binary gIGC\n")
		assertPack(t, packFiles(t, longFiles, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), "{\n  \"blob\": \"gIGC\"\n}")
	}

	quoted := map[string]string{"data.yml": "blob: !!binary \"aGVsbG8=\"\n"}
	assertPack(t, packFiles(t, quoted, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "blob: !!binary \"aGVsbG8=\"\n")
	assertPack(t, packFiles(t, quoted, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "{\n  \"blob\": \"aGVsbG8=\"\n}")

	spaced := map[string]string{"data.yml": "blob: !!binary \"aGVs bG8=\"\n"}
	assertPack(t, packFiles(t, spaced, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "blob: !!binary \"aGVs bG8=\"\n")
	assertPack(t, packFiles(t, spaced, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, false), "{\n  \"blob\": \"aGVsbG8=\"\n}")

	invalid := map[string]string{"data.yml": "blob: !!binary \"not!valid\"\n"}
	assertPack(t, packFiles(t, invalid, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "blob: !!binary \"not!valid\"\n")
	assertPack(t, packFiles(t, invalid, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "{\n  \"blob\": \"not!valid\"\n}")

	empty := map[string]string{"data.yml": "empty: !!binary\nquoted: !!binary \"\"\n"}
	assertPack(t, packFiles(t, empty, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "empty: !!binary\nquoted: !!binary \"\"\n")
	assertPack(t, packFiles(t, empty, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "{\n  \"empty\": \"\",\n  \"quoted\": \"\"\n}")
}

func TestPack_Binary_KeyNormalisation(t *testing.T) {
	files := map[string]string{"data.yml": "123: !!binary gIGC\ntrue: !!binary aGVsbG8=\nname: plain\n"}
	canonYAML := "" +
		"true: !!binary aGVsbG8=\n" +
		"123: !!binary gIGC\n" +
		"name: plain\n"
	preserveYAML := "" +
		"123: !!binary gIGC\n" +
		"true: !!binary aGVsbG8=\n" +
		"name: plain\n"
	jsonWant := `{
  "true": "aGVsbG8=",
  "123": "gIGC",
  "name": "plain"
}`
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), canonYAML)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false), preserveYAML)
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), jsonWant)
	}
}

func TestPack_Binary_BinaryKey(t *testing.T) {
	files := map[string]string{"data.yml": "!!binary gIGC: kept\nname: plain\n"}
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got := packFiles(t, files, fyaml.FormatYAML, mode, fyaml.MergeShallow, false, false)
		if !strings.Contains(got, "!!binary gIGC") || !strings.Contains(got, "name: plain") || !strings.Contains(got, "kept") {
			t.Fatalf("binary key not preserved:\n%s", got)
		}
		js := packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false)
		assertPack(t, js, "{\n  \"name\": \"plain\",\n  \"gIGC\": \"kept\"\n}")
	}
}

func TestPack_Binary_MergeKey(t *testing.T) {
	src := "" +
		"base: &base\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"item:\n" +
		"  <<: *base\n" +
		"  name: extra\n"
	want := "" +
		"base:\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"item:\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"  name: extra\n"
	assertPack(t, packFiles(t, map[string]string{"data.yml": src}, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), want)
	assertPack(t, packFiles(t, map[string]string{"data.yml": src}, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), `{
  "base": {
    "blob": "gIGC",
    "count": 1
  },
  "item": {
    "blob": "gIGC",
    "count": 1,
    "name": "extra"
  }
}`)
}

func TestPack_Binary_MultiDocMerge(t *testing.T) {
	src := "" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  keep: 1\n" +
		"---\n" +
		"group:\n" +
		"  extra: 2\n" +
		"  text: !!binary aGVsbG8=\n"
	shallow := "" +
		"group:\n" +
		"  extra: 2\n" +
		"  text: !!binary aGVsbG8=\n"
	deep := "" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  extra: 2\n" +
		"  keep: 1\n" +
		"  text: !!binary aGVsbG8=\n"
	preserveDeep := "" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  keep: 1\n" +
		"  extra: 2\n" +
		"  text: !!binary aGVsbG8=\n"
	files := map[string]string{"data.yml": src}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), shallow)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeDeep, false, false), deep)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false), shallow)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeDeep, false, false), preserveDeep)
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeDeep, false, false), `{
  "group": {
    "blob": "gIGC",
    "extra": 2,
    "keep": 1,
    "text": "aGVsbG8="
  }
}`)
	}
}

func TestPack_Binary_TwoFileMerge(t *testing.T) {
	files := map[string]string{
		"a.yml": "group:\n  blob: !!binary gIGC\n  keep: 1\nitems:\n  - !!binary gIGC\n",
		"b.yml": "group:\n  extra: 2\n  text: !!binary aGVsbG8=\nitems:\n  - !!binary aGVsbG8=\n  - keep\n",
	}
	shallow := "" +
		"group:\n" +
		"  extra: 2\n" +
		"  text: !!binary aGVsbG8=\n" +
		"items:\n" +
		"- !!binary aGVsbG8=\n" +
		"- keep\n"
	deep := "" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  extra: 2\n" +
		"  keep: 1\n" +
		"  text: !!binary aGVsbG8=\n" +
		"items:\n" +
		"- !!binary aGVsbG8=\n" +
		"- keep\n"
	preserveDeep := "" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  keep: 1\n" +
		"  extra: 2\n" +
		"  text: !!binary aGVsbG8=\n" +
		"items:\n" +
		"- !!binary aGVsbG8=\n" +
		"- keep\n"
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), shallow)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeDeep, false, false), deep)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false), shallow)
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeDeep, false, false), preserveDeep)
}

func TestPack_Binary_Anchors(t *testing.T) {
	same := "defined: &payload !!binary aGVsbG8=\ncopied: *payload\n"
	assertPack(t, packFiles(t, map[string]string{"data.yml": same}, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"copied: !!binary aGVsbG8=\ndefined: !!binary aGVsbG8=\n")
	preserve := packFiles(t, map[string]string{"data.yml": same}, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, false)
	for _, piece := range []string{"&payload", "*payload", "!!binary aGVsbG8="} {
		if !strings.Contains(preserve, piece) {
			t.Fatalf("preserve YAML missing %q\n%s", piece, preserve)
		}
	}
	if strings.Contains(preserve, "hello") {
		t.Fatalf("preserve decoded binary:\n%s", preserve)
	}
	assertPack(t, packFiles(t, map[string]string{"data.yml": same}, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, false),
		"{\n  \"copied\": \"aGVsbG8=\",\n  \"defined\": \"aGVsbG8=\"\n}")

	// Definition file sorts first so preserve mode sees the anchor before aliases.
	cross := map[string]string{
		"a_def.yml":   "defined: &payload !!binary gIGC\ntext: &text !!binary aGVsbG8=\ngroup: &group\n  blob: !!binary gIGC\n  count: 1\n",
		"b_use.yml":   "copied: *payload\ntext_copy: *text\ngroup_copy: *group\n",
		"c_again.yml": "again: *payload\ngroup_again: *group\n",
	}
	want := "" +
		"again: !!binary gIGC\n" +
		"copied: !!binary gIGC\n" +
		"defined: !!binary gIGC\n" +
		"group:\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"group_again:\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"group_copy:\n" +
		"  blob: !!binary gIGC\n" +
		"  count: 1\n" +
		"text: !!binary aGVsbG8=\n" +
		"text_copy: !!binary aGVsbG8=\n"
	assertPack(t, packFiles(t, cross, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, true), want)
	again := packFiles(t, cross, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, false, true)
	if !strings.Contains(again, "!!binary gIGC") || !strings.Contains(again, "!!binary aGVsbG8=") {
		t.Fatalf("preserve cross-file binary lost:\n%s", again)
	}
	js := packFiles(t, cross, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, false, true)
	for _, piece := range []string{`"again": "gIGC"`, `"text_copy": "aGVsbG8="`, `"blob": "gIGC"`} {
		if !strings.Contains(js, piece) {
			t.Fatalf("JSON anchors missing %q\n%s", piece, js)
		}
	}
}

func TestPack_Binary_Includes(t *testing.T) {
	files := map[string]string{
		"root.yml": "main: !include inc/blob.yml\n",
		"inc/blob.yml": "" +
			"raw: !!binary gIGC\n" +
			"text: !!binary aGVsbG8=\n" +
			"wrapped: !!binary |-\n" +
			"  aGVs\n" +
			"  bG8=\n",
	}
	want := "" +
		"inc:\n" +
		"  blob:\n" +
		"    raw: !!binary gIGC\n" +
		"    text: !!binary aGVsbG8=\n" +
		"    wrapped: !!binary |-\n" +
		"      aGVs\n" +
		"      bG8=\n" +
		"main:\n" +
		"  raw: !!binary gIGC\n" +
		"  text: !!binary aGVsbG8=\n" +
		"  wrapped: !!binary |-\n" +
		"    aGVs\n" +
		"    bG8=\n"
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, true, false), want)
	preserve := packFiles(t, files, fyaml.FormatYAML, fyaml.ModePreserve, fyaml.MergeShallow, true, false)
	if !strings.Contains(preserve, "!!binary gIGC") || !strings.Contains(preserve, "!!binary aGVsbG8=") || !strings.Contains(preserve, "aGVs") {
		t.Fatalf("preserve include lost binary:\n%s", preserve)
	}
	jsonWant := `{
  "inc": {
    "blob": {
      "raw": "gIGC",
      "text": "aGVsbG8=",
      "wrapped": "aGVsbG8="
    }
  },
  "main": {
    "raw": "gIGC",
    "text": "aGVsbG8=",
    "wrapped": "aGVsbG8="
  }
}`
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, true, false), jsonWant)
	}

	withAnchor := map[string]string{
		"b_def.yml":     "payload: &payload !!binary aGVsbG8=\n",
		"main.yml":      "item: !include inc/piece.yml\n",
		"inc/piece.yml": "copied: *payload\n",
	}
	assertPack(t, packFiles(t, withAnchor, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, true, true),
		"inc:\n  piece:\n    copied: !!binary aGVsbG8=\nitem:\n  copied: !!binary aGVsbG8=\npayload: !!binary aGVsbG8=\n")
	assertPack(t, packFiles(t, withAnchor, fyaml.FormatJSON, fyaml.ModeCanonical, fyaml.MergeShallow, true, true), `{
  "inc": {
    "piece": {
      "copied": "aGVsbG8="
    }
  },
  "item": {
    "copied": "aGVsbG8="
  },
  "payload": "aGVsbG8="
}`)
}

func TestPack_Binary_NestedDirectory(t *testing.T) {
	files := map[string]string{"sub/item.yml": "blob: !!binary gIGC\nnote: keep\n"}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false),
		"sub:\n  item:\n    blob: !!binary gIGC\n    note: keep\n")
	assertPack(t, packFiles(t, files, fyaml.FormatJSON, fyaml.ModePreserve, fyaml.MergeShallow, false, false), `{
  "sub": {
    "item": {
      "blob": "gIGC",
      "note": "keep"
    }
  }
}`)
}

func TestPack_Binary_Folded(t *testing.T) {
	// Folding inserts spaces. Canonical YAML emits the compact base64 text.
	// Preserve YAML keeps the folded node; reloading it is invalid base64, so
	// preserve mode reports that. JSON strips the whitespace in both modes.
	files := map[string]string{"data.yml": "blob: !!binary >\n  aGVs\n  bG8=\n"}
	assertPack(t, packFiles(t, files, fyaml.FormatYAML, fyaml.ModeCanonical, fyaml.MergeShallow, false, false), "blob: !!binary aGVsbG8=\n")
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		assertPack(t, packFiles(t, files, fyaml.FormatJSON, mode, fyaml.MergeShallow, false, false), "{\n  \"blob\": \"aGVsbG8=\"\n}")
	}

	dir := createTestDir(t, files)
	opts := testOpts(dir, fyaml.FormatYAML, false, false, fyaml.ModePreserve, fyaml.MergeShallow)
	_, err := fyaml.Pack(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "base64") {
		t.Fatalf("preserve YAML of folded !!binary: got %v", err)
	}
}

func TestPack_Binary_CycleStillErrors(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"bad.yml": "a: &a\n  b: *a\n  blob: !!binary gIGC\n",
	})
	cases := []struct {
		format fyaml.Format
		mode   fyaml.Mode
	}{
		{fyaml.FormatYAML, fyaml.ModeCanonical},
		{fyaml.FormatJSON, fyaml.ModePreserve},
	}
	for _, tc := range cases {
		opts := testOpts(dir, tc.format, false, false, tc.mode, fyaml.MergeShallow)
		_, err := fyaml.Pack(context.Background(), opts)
		if err == nil || !strings.Contains(err.Error(), "contains itself") {
			t.Fatalf("%s %s: got %v", tc.mode, tc.format, err)
		}
	}
}

func TestPack_BinaryFixture_JSON(t *testing.T) {
	want, err := os.ReadFile("testdata/binary/expected.json")
	if err != nil {
		t.Fatalf("read expected json: %v", err)
	}
	want = bytes.TrimSuffix(want, []byte("\n"))
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		opts := testOpts("testdata/binary/input", fyaml.FormatJSON, false, false, mode, fyaml.MergeShallow)
		got, err := fyaml.Pack(context.Background(), opts)
		if err != nil {
			t.Fatalf("Pack(%s) error = %v", mode, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s JSON mismatch\n--- got ---\n%s--- want ---\n%s", mode, got, want)
		}
	}
}

func TestPack_JSONKeysMatchCanonicalYAML(t *testing.T) {
	cases := []struct {
		name, src string
	}{
		{"example", "~: a\n0x10: b\n1e3: c\n.inf: d\n1.0: e\n"},
		{"int and float", "1: x\n1.0: y\n"},
		{"numbers then string", "9: a\n10: b\nb: c\n"},
	}
	for _, tt := range cases {
		for _, norm := range []bool{false, true} {
			name := tt.name + "/default"
			if norm {
				name = tt.name + "/normalize"
			}
			t.Run(name, func(t *testing.T) {
				dir := createTestDir(t, map[string]string{"k.yml": tt.src})
				yamlOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, NormalizeValues: norm})
				if err != nil {
					t.Fatal(err)
				}
				jsonOut, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, NormalizeValues: norm})
				if err != nil {
					t.Fatal(err)
				}
				if tt.name == "int and float" && norm {
					if !strings.Contains(string(yamlOut), "1: x\n1.0: 'y'\n") {
						t.Fatalf("normalized YAML should keep 1 and 1.0 apart:\n%s", yamlOut)
					}
				}
				if tt.name == "example" && norm {
					if !strings.Contains(string(yamlOut), "1.0: e\n") || !strings.Contains(string(yamlOut), "1000.0: c\n") {
						t.Fatalf("normalized YAML should keep float keys as floats:\n%s", yamlOut)
					}
				}
				yamlKeys := topLevelYAMLKeys(string(yamlOut))
				jsonKeys := jsonObjectKeys(t, jsonOut)
				if strings.Join(yamlKeys, ",") != strings.Join(jsonKeys, ",") {
					t.Fatalf("JSON keys %v, canonical YAML keys %v\nYAML:\n%sJSON:\n%s", jsonKeys, yamlKeys, yamlOut, jsonOut)
				}
			})
		}
	}
}

func topLevelYAMLKeys(doc string) []string {
	var keys []string
	for _, line := range strings.Split(doc, "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, _, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		keys = append(keys, strings.Trim(key, `"'`))
	}
	return keys
}

func jsonObjectKeys(t *testing.T, doc []byte) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(doc)))
	tok, err := dec.Token()
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		t.Fatalf("JSON is not an object: %s", doc)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		key, ok := tok.(string)
		if !ok {
			t.Fatalf("JSON key is %T", tok)
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func TestPack_JSON_NonFiniteValues(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"inf", map[string]string{"a/x.yml": "i: .inf\n"},
			".inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"negative inf", map[string]string{"a/x.yml": "i: -.inf\n"},
			"-.inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"nan", map[string]string{"a/x.yml": "i: .nan\n"},
			".nan at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"plus inf", map[string]string{"a/x.yml": "i: +.inf\n"},
			"+.inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"Inf", map[string]string{"a/x.yml": "i: .Inf\n"},
			".Inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"INF", map[string]string{"a/x.yml": "i: .INF\n"},
			".INF at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"NaN", map[string]string{"a/x.yml": "i: .NaN\n"},
			".NaN at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"NAN", map[string]string{"a/x.yml": "i: .NAN\n"},
			".NAN at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"negative Inf", map[string]string{"a/x.yml": "i: -.Inf\n"},
			"-.Inf at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"included file", map[string]string{
			"a.yml":     "x: !include .vals.yml\n",
			".vals.yml": "n: .nan\n",
		}, ".nan at .vals.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"nested in a list", map[string]string{"a/x.yml": "items: [1, .inf, 2]\n"},
			".inf at a/x.yml:1:12 cannot be written as JSON (JSON has no infinity or NaN)"},
		{"first of two values", map[string]string{"a/x.yml": "a: .nan\nb: .inf\n"},
			".nan at a/x.yml:1:4 cannot be written as JSON (JSON has no infinity or NaN)"},
	}
	for _, tt := range tests {
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			t.Run(tt.name+"/"+string(mode), func(t *testing.T) {
				_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
					Dir: createTestDir(t, tt.files), Format: fyaml.FormatJSON, Mode: mode,
				})
				if err == nil || err.Error() != tt.want {
					t.Fatalf("error = %v, want %s", err, tt.want)
				}
			})
		}
	}
}

func TestPack_JSON_NonFiniteKeysBecomeStrings(t *testing.T) {
	dir := createTestDir(t, map[string]string{"k.yml": ".inf: 1\n.nan: 2\n-.inf: 3\n"})
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, Mode: mode})
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		want := "{\n  \".inf\": 1,\n  \".nan\": 2,\n  \"-.inf\": 3\n}"
		if string(got) != want {
			t.Errorf("%s JSON got:\n%s\nwant:\n%s", mode, got, want)
		}
	}
}

func TestPack_YAML_NonFiniteValuesUnchanged(t *testing.T) {
	files := map[string]string{
		"a/x.yml":   "i: .inf\nn: .nan\nm: -.inf\n",
		"list.yml":  "items: [1, .inf, .nan]\n",
		"keys.yml":  ".inf: 1\n.nan: 2\n",
		"inc.yml":   "x: !include .vals.yml\n",
		".vals.yml": "n: .NaN\n",
	}
	dir := createTestDir(t, files)
	for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
		got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatYAML, Mode: mode})
		if err != nil {
			t.Fatalf("%s YAML: %v", mode, err)
		}
		text := string(got)
		for _, piece := range []string{".inf", ".nan", "-.inf", ".NaN"} {
			if !strings.Contains(text, piece) {
				t.Errorf("%s YAML missing %q:\n%s", mode, piece, text)
			}
		}
	}
}

func TestPack_JSON_ReplacedNonFiniteValue(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"@a.yml": "i: .inf\n",
		"@b.yml": "i: 1\n",
	})
	got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Format: fyaml.FormatJSON, Mode: fyaml.ModeCanonical})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"i\": 1\n}"; string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
