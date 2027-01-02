package filetree

import (
	"bytes"
	"math"
	"math/rand"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// Normalized values use go-yaml's spelling, except floats, which keep a float
// spelling so YAML 1.1 and 1.2 both read them as floats.
func TestEncodeYAML_MatchesGoYAML(t *testing.T) {
	scalars := []string{
		"1", "+1", "0x10", "0755", "0o17", "0b101", "1_000", "-9223372036854775808", "18446744073709551615", "99999999999999999999",
		"1.0", "1.10", "1e3", "0.1e-7", ".5", "-0.0", "1e400", ".inf", "-.inf", ".nan",
		"true", "True", "yes", `"yes"`, "'on'", "N", "null", "~", `""`, `"null"`, `"true"`, `"1"`, `"1.5"`, `"0x10"`,
		"2020-01-02", "2020-01-02T03:04:05Z", "2020-01-02 03:04:05.12 +02:00", `"2020-01-02"`,
		"12:30:45", `"12:30"`, `"1:99"`, "+1:30", `"<<"`, "=", `"-"`, `"- a"`, `"# x"`, `"a: b"`, `"a #b"`, `" lead"`, `"trail "`, `"*a"`, `"&a"`, `"[a"`, `"!a"`, `"%a"`, `"@a"`,
		`"a\nb"`, `"a\n"`, `"\n"`, `"a\n\n"`, `"  a\nb"`, `"\n a"`, `" \n "`, `"a \nb"`, `"a\r\nb"`, `"tab\tx"`, `"\t"`, `"\x07"`, `"\u00e9\u2028"`, `"\U0001F600"`,
		"!!str 12", `!!int "7"`, "!!float 3", `!!bool "true"`, `!!null ""`, "{}", "[]", "[1, [a, {b: c}]]", "'it''s'",
		strings.Repeat("long words ", 30) + "end",
	}
	for _, quote := range []string{"", "single", "double"} {
		opts := &Options{Indent: 2, QuotePreference: quote, NormalizeValues: true}
		for _, scalar := range scalars {
			src := "v: " + scalar + "\nl: [" + scalar + "]\n"
			var value any
			assertNoError(t, yaml.Load([]byte(src), &value))
			want, err := yaml.Dump(value, opts.DumperOptions()...)
			assertNoError(t, err)
			resolved, err := ResolveNode(parseContent(t, src), nil)
			assertNoError(t, err)
			got, err := EncodeYAML(resolved, opts)
			assertNoError(t, err)
			if f, ok := mappingFloat(t, resolved, "v"); ok {
				if spell := formatFloat(f); !strings.Contains(string(got), "v: "+spell+"\n") || !strings.Contains(string(got), "- "+spell+"\n") {
					t.Errorf("quote %q: %s\ngot:\n%s\nwant float spelling %s", quote, scalar, got, spell)
				}
				continue
			}
			if string(got) != string(want) {
				t.Errorf("quote %q: %s\ngot:\n%s\nwant:\n%s", quote, scalar, got, want)
			}
		}
	}
}

func mappingFloat(t *testing.T, n *yaml.Node, key string) (float64, bool) {
	t.Helper()
	if n.Kind == yaml.DocumentNode {
		n = n.Content[0]
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != key {
			continue
		}
		v, err := ScalarValue(n.Content[i+1])
		assertNoError(t, err)
		f, ok := v.(float64)
		return f, ok
	}
	t.Fatalf("missing key %s", key)
	return 0, false
}

// Canonical output uses go-yaml's key order. Normalized float keys keep a float
// spelling, so 2 and 2.0 stay two keys.
func TestEncodeYAML_KeyOrderMatchesGoYAML(t *testing.T) {
	keys := []string{
		"true", "false", "null", "0", "1", "2", "10", "-5", "1.5", "2.0", "-.inf", ".inf", "1e3",
		"9223372036854775806", "9223372036854775807", "9223372036854775808", "18446744073709551615", "18446744073709551614",
		`""`, "a", "b", "B", "Z", "é", "a1", "a2", "a10", "a01", "a001", "a100", "a1b", "a10b", "a2b", "item9", "item10",
		"a-b", "a_b", "a.b", "ab", "_x", "-x", "x-1", "x-10", "x-2", `"1x"`, `"01"`, `"010"`, `"09"`, `"100"`, `"99"`,
		"v1.2.3", "v1.10.0", "v1.9", `"a b"`, `"!"`, `"~"`, `"٣"`, `"a٣"`, "日本", "a日", `"yes"`,
	}
	rng := rand.New(rand.NewSource(1))
	for range 300 {
		rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		src := strings.Join(keys[:12], ": x\n") + ": x\n"
		resolved, err := ResolveNode(parseContent(t, src), nil)
		assertNoError(t, err)
		got, err := EncodeYAML(resolved, &Options{NormalizeValues: true})
		assertNoError(t, err)
		assertNormalizedKeysSorted(t, got)
	}
}

func assertNormalizedKeysSorted(t *testing.T, got []byte) {
	t.Helper()
	keys := mappingKeyNodes(t, got)
	if len(keys) != 12 {
		t.Fatalf("got %d keys, want 12\n%s", len(keys), got)
	}
	for i := 1; i < len(keys); i++ {
		prev, err := ScalarValue(keys[i-1])
		assertNoError(t, err)
		cur, err := ScalarValue(keys[i])
		assertNoError(t, err)
		if lessKey(cur, prev) {
			t.Fatalf("keys out of order: %#v before %#v\n%s", prev, cur, got)
		}
	}
	for _, key := range keys {
		id, err := ScalarValue(key)
		assertNoError(t, err)
		if f, ok := id.(float64); ok && key.Value != formatFloat(f) {
			t.Fatalf("float key %q, want %s\n%s", key.Value, formatFloat(f), got)
		}
	}
}

func mappingKeyNodes(t *testing.T, doc []byte) []*yaml.Node {
	t.Helper()
	var n yaml.Node
	assertNoError(t, yaml.Unmarshal(doc, &n))
	if n.Kind == yaml.DocumentNode {
		n = *n.Content[0]
	}
	keys := make([]*yaml.Node, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		keys = append(keys, n.Content[i])
	}
	return keys
}

// go-yaml does not order date and !!binary keys, so its output changed between runs.
func TestEncodeYAML_OrdersDateAndBinaryKeys(t *testing.T) {
	src := "!!binary Yg==: 1\n2021-01-01: 2\nz: 3\n!!binary YQ==: 4\n2019-01-01: 5\n10: 6\nnull: 7\n2020-01-01: 8\n"
	want := "10: 6\nnull: 7\nz: 3\n" +
		"2019-01-01: 5\n2020-01-01: 8\n2021-01-01: 2\n" +
		"!!binary YQ==: 4\n!!binary Yg==: 1\n"
	normalized := "10: 6\nnull: 7\nz: 3\n" +
		"2019-01-01T00:00:00Z: 5\n2020-01-01T00:00:00Z: 8\n2021-01-01T00:00:00Z: 2\n" +
		"!!binary YQ==: 4\n!!binary Yg==: 1\n"
	for range 20 {
		if got, _ := canonicalOf(t, src, nil); got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		if got, _ := canonicalOf(t, src, &Options{NormalizeValues: true}); got != normalized {
			t.Fatalf("normalized got:\n%s\nwant:\n%s", got, normalized)
		}
	}
}

func TestLessKey_AllTypes(t *testing.T) {
	ascending := []any{
		math.Inf(-1), false, 0, true, 1, int64(math.MaxInt64 - 1), int64(math.MaxInt64), uint64(math.MaxUint64 - 1), uint64(math.MaxUint64),
		nil, "a", binaryText("YQ=="),
	}
	for i := range ascending {
		for j := range ascending {
			if got, want := lessKey(ascending[i], ascending[j]), i < j; got != want {
				t.Errorf("lessKey(%#v, %#v) = %v, want %v", ascending[i], ascending[j], got, want)
			}
		}
	}
}

// A plain << that is not a merge key is text. go-yaml's decoder dropped it.
func TestEncode_MergeTextAsValue(t *testing.T) {
	got, gotJSON := canonicalOf(t, "a: <<\nb: [1, <<, 2]\n", nil)
	if want := "a: <<\nb:\n- 1\n- <<\n- 2\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got, _ := canonicalOf(t, "a: <<\nb: [1, <<, 2]\n", &Options{NormalizeValues: true}); got != "a: '<<'\nb:\n- 1\n- '<<'\n- 2\n" {
		t.Errorf("normalized got:\n%s", got)
	}
	if want := "{\n  \"a\": \"\\u003c\\u003c\",\n  \"b\": [\n    1,\n    \"\\u003c\\u003c\",\n    2\n  ]\n}"; gotJSON != want {
		t.Errorf("got:\n%s\nwant:\n%s", gotJSON, want)
	}
}

func TestEncode_NaNKeysKeepValues(t *testing.T) {
	if got, _ := canonicalOf(t, ".nan: 1\n", nil); got != ".nan: 1\n" {
		t.Errorf("got:\n%s", got)
	}
}

func TestEncode_Binary(t *testing.T) {
	tests := []struct {
		name, src, wantYAML, wantJSON string
	}{
		{"plain", "v: !!binary gIGC\n", "v: !!binary gIGC\n", "gIGC"},
		{"quoted", "v: !!binary \"gIGC\"\n", "v: !!binary \"gIGC\"\n", "gIGC"},
		{"long tag", "v: !<tag:yaml.org,2002:binary> gIGC\n", "v: !!binary gIGC\n", "gIGC"},
		{"literal block", "v: !!binary |-\n  aGVs\n  bG8=\n", "v: !!binary |-\n  aGVs\n  bG8=\n", "aGVsbG8="},
		{"folded block", "v: !!binary >\n  aGVs\n  bG8=\n", "v: !!binary aGVsbG8=\n", "aGVsbG8="},
		{"not decoded", "v: !!binary \"not base64\"\n", "v: !!binary \"not base64\"\n", "notbase64"},
		{"alias", "x: &x {v: !!binary gIGC}\n<<: *x\n", "v: !!binary gIGC\nx:\n  v: !!binary gIGC\n", "gIGC"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotJSON := canonicalOf(t, tt.src, nil)
			if got != tt.wantYAML {
				t.Errorf("YAML got:\n%s\nwant:\n%s", got, tt.wantYAML)
			}
			if !strings.Contains(gotJSON, `"v": "`+tt.wantJSON+`"`) {
				t.Errorf("JSON got:\n%s\nwant v = %q", gotJSON, tt.wantJSON)
			}
		})
	}
}

func TestEncode_BinaryKeyIsNotStringKey(t *testing.T) {
	got, _ := canonicalOf(t, "!!binary aGk=: 1\nother: 2\n", nil)
	if want := "other: 2\n!!binary aGk=: 1\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	a, b := newScalarKey("aGk="), &yaml.Node{Kind: yaml.ScalarNode, Tag: tagBinary, Value: "aGk="}
	if keyValue(a) == keyValue(b) {
		t.Error("a !!binary key and a string key with the same text should differ")
	}

	intKey := parseContent(t, "1: a\n").Content[0]
	hexKey := parseContent(t, "0x1: a\n").Content[0]
	strKey := parseContent(t, "\"1\": a\n").Content[0]
	floatKey := parseContent(t, "1.0: a\n").Content[0]
	if keyValue(intKey) != keyValue(hexKey) {
		t.Error("1 and 0x1 should be the same key")
	}
	if keyValue(intKey) == keyValue(strKey) {
		t.Error("1 and \"1\" should be different keys")
	}
	if keyValue(intKey) == keyValue(floatKey) {
		t.Error("1 and 1.0 should be different keys")
	}

	aliased := parseContent(t, "k: &k 1\n? *k\n: aliased\n")
	if keyValue(aliased.Content[2]) != keyValue(intKey) {
		t.Error("an alias key should use the aliased value")
	}

	if err := CheckPackedYAML([]byte("1: one\n\"1\": quoted\n")); err != nil {
		t.Errorf("1 and \"1\" should be valid together: %v", err)
	}
	if err := CheckPackedYAML([]byte("1: one\n0x1: hex\n")); err == nil {
		t.Error("1 and 0x1 should be the same key")
	}
	if err := CheckPackedYAML([]byte("a: 1\na: 2\n")); err == nil {
		t.Error("duplicate text keys should still fail")
	}
	if err := CheckPackedYAML([]byte("a: *x\nx: &x 1\n")); err == nil || !strings.Contains(err.Error(), `unknown anchor "x"`) {
		t.Error("an alias before its anchor should fail")
	}
	if err := CheckPackedYAML([]byte("blob: !!binary >\n  aGVs\n  bG8=\n")); err == nil {
		t.Error("folded !!binary should still fail construct validation")
	}
	if err := CheckPackedYAML(nil); err != nil {
		t.Errorf("empty YAML should be valid: %v", err)
	}
}

func TestEncodeYAML_InvalidUTF8BecomesBinary(t *testing.T) {
	got, err := EncodeYAML(&yaml.Node{Kind: yaml.ScalarNode, Value: "x\xff"}, nil)
	assertNoError(t, err)
	if string(got) != "!!binary eP8=\n" {
		t.Errorf("got %q", got)
	}
}

func TestEncodeJSON(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"scalars", "[1, 0x10, 1.50, true, null, text, 2020-01-02, \"a<b\"]", `[1,16,1.5,true,null,"text","2020-01-02T00:00:00Z","a\u003cb"]`},
		{"empty", "a: {}\nb: []\n", `{"a":{},"b":[]}`},
		{"keys become strings and sort like canonical YAML", "10: a\n9: b\ntrue: c\n3.14: d\nnull: e\n", `{"true":"c","3.14":"d","9":"b","10":"a","null":"e"}`},
		{"nested", "a:\n  1: [{2: x}]\n", `{"a":{"1":[{"2":"x"}]}}`},
		{"int and float keys stay apart", "1: a\n\"0x1\": b\n0b1: c\n1.0: d\n", `{"0b1":"c","1.0":"d","0x1":"b"}`},
	}
	for _, tt := range tests {
		for _, mode := range []Mode{ModeCanonical, ModePreserve} {
			t.Run(tt.name+"/"+string(mode), func(t *testing.T) {
				node := parseContent(t, tt.src)
				if mode == ModeCanonical {
					var err error
					node, err = ResolveNode(node, nil)
					assertNoError(t, err)
				}
				got, err := EncodeJSON(node, &Options{Mode: mode})
				assertNoError(t, err)
				compact := strings.NewReplacer("\n", "", " ", "").Replace(string(got))
				if compact != tt.want {
					t.Errorf("got:\n%s\nwant:\n%s", compact, tt.want)
				}
			})
		}
	}
}

func TestEncodeJSON_Errors(t *testing.T) {
	_, err := EncodeJSON(parseContent(t, ".inf"), nil)
	assertErrorContains(t, err, ".inf at :1:1 cannot be written as JSON (JSON has no infinity or NaN)")
	_, err = EncodeJSON(parseContent(t, "a: 1\na: 2\n"), &Options{Mode: ModePreserve})
	assertErrorContains(t, err, "failed to decode node for JSON")
}

func TestEncodeJSON_NonFiniteValues(t *testing.T) {
	const reason = " cannot be written as JSON (JSON has no infinity or NaN)"
	resolved, err := ResolveNode(parseContent(t, "a: .inf\n"), nil)
	assertNoError(t, err)
	origins := NewTagOrigins()
	origins.Files[resolved.Content[1]] = "a.yml"
	_, err = EncodeJSON(resolved, &Options{TagOrigins: origins})
	if err == nil || err.Error() != ".inf at a.yml:1:4"+reason {
		t.Fatalf("mapping error = %v", err)
	}

	_, err = EncodeJSON(parseContent(t, "[1, .nan]\n"), nil)
	if err == nil || err.Error() != ".nan at :1:5"+reason {
		t.Fatalf("sequence error = %v", err)
	}

	nested, err := ResolveNode(parseContent(t, "a:\n  b: [.INF]\n"), nil)
	assertNoError(t, err)
	_, err = EncodeJSON(nested, &Options{Mode: ModePreserve})
	if err == nil || err.Error() != ".INF at :2:7"+reason {
		t.Fatalf("nested error = %v", err)
	}

	got, err := EncodeJSON(parseContent(t, ".inf: 1\n.nan: 2\n"), nil)
	assertNoError(t, err)
	if compact := strings.NewReplacer("\n", "", " ", "").Replace(string(got)); compact != `{".inf":1,".nan":2}` {
		t.Errorf("keys got %s", compact)
	}

	if err := checkJSONValues(nil, nil); err != nil {
		t.Fatal(err)
	}
	if jsonNonFinite(&yaml.Node{Kind: yaml.MappingNode}) {
		t.Fatal("a mapping is not infinity or NaN")
	}
	if jsonNonFinite(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "nope"}) {
		t.Fatal("an unreadable scalar is not treated as infinity or NaN")
	}
}

func TestEncodeJSON_KeysAsWritten(t *testing.T) {
	src := "~: a\n0x10: b\n1e3: c\n.inf: d\n1.0: e\n"
	wantDefault := `{"1.0":"e","0x10":"b","1e3":"c",".inf":"d","~":"a"}`
	wantNorm := `{"1.0":"e","16":"b","1000.0":"c",".inf":"d","null":"a"}`
	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		t.Run(string(mode), func(t *testing.T) {
			node := parseContent(t, src)
			if mode == ModeCanonical {
				var err error
				node, err = ResolveNode(node, nil)
				assertNoError(t, err)
			}
			got, err := EncodeJSON(node, &Options{Mode: mode})
			assertNoError(t, err)
			if compact := compactJSON(got); compact != wantDefault {
				t.Errorf("default got %s, want %s", compact, wantDefault)
			}
			got, err = EncodeJSON(node, &Options{Mode: mode, NormalizeValues: true})
			assertNoError(t, err)
			if compact := compactJSON(got); compact != wantNorm {
				t.Errorf("normalized got %s, want %s", compact, wantNorm)
			}
		})
	}

	got, err := EncodeJSON(parseContent(t, "hello: a\n\"0x10\": b\n'1.0': c\n"), nil)
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"0x10":"b","1.0":"c","hello":"a"}` {
		t.Errorf("string keys got %s", compact)
	}

	resolvedBool, err := ResolveNode(parseContent(t, "true: t\nfalse: f\nTrue: u\n"), nil)
	assertNoError(t, err)
	got, err = EncodeJSON(resolvedBool, nil)
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"false":"f","True":"u"}` {
		t.Errorf("boolean keys got %s", compact)
	}

	got, err = EncodeJSON(parseContent(t, "1: a\n1.0: b\n"), nil)
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"1":"a","1.0":"b"}` {
		t.Errorf("1 then 1.0 got %s", compact)
	}
	got, err = EncodeJSON(parseContent(t, "1.0: a\n1: b\n"), nil)
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"1":"b","1.0":"a"}` {
		t.Errorf("1.0 then 1 got %s", compact)
	}
	got, err = EncodeJSON(parseContent(t, "1: a\n1.0: b\n"), &Options{NormalizeValues: true})
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"1":"a","1.0":"b"}` {
		t.Errorf("normalized 1 and 1.0 got %s", compact)
	}
	resolvedHex, err := ResolveNode(parseContent(t, "0x10: a\n16: b\n"), nil)
	assertNoError(t, err)
	got, err = EncodeJSON(resolvedHex, &Options{NormalizeValues: true})
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"16":"b"}` {
		t.Errorf("normalized same int key got %s", compact)
	}

	got, err = EncodeJSON(parseContent(t, ": empty\n"), nil)
	assertNoError(t, err)
	if compact := compactJSON(got); compact != `{"null":"empty"}` {
		t.Errorf("empty key got %s", compact)
	}

	if _, err := jsonKeySpelling(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "nope"}, &Options{NormalizeValues: true}); err == nil {
		t.Fatal("unreadable normalized key should fail")
	}

	bad := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!int", Value: "nope"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
	}}
	if _, err := EncodeJSON(bad, nil); err == nil {
		t.Fatal("unreadable key should fail")
	}
	if _, err := EncodeJSON(bad, &Options{NormalizeValues: true}); err == nil {
		t.Fatal("unreadable normalized mapping key should fail")
	}

	nested := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "a"},
		{Kind: yaml.ScalarNode, Tag: "!!int", Value: "nope"},
	}}
	if err := writeJSONObject(&bytes.Buffer{}, nested, nil); err == nil {
		t.Fatal("unreadable nested value should fail")
	}
}

func compactJSON(b []byte) string {
	return strings.NewReplacer("\n", "", " ", "").Replace(string(b))
}

func TestEncode_NilNode(t *testing.T) {
	for _, mode := range []Mode{ModeCanonical, ModePreserve} {
		opts := &Options{Mode: mode}
		y, err := EncodeYAML(nil, opts)
		assertNoError(t, err)
		j, err := EncodeJSON(nil, opts)
		assertNoError(t, err)
		if string(y) != "null\n" || string(j) != "null" {
			t.Errorf("%s: YAML %q, JSON %q", mode, y, j)
		}
	}
}
