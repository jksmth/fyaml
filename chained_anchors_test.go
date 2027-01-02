package fyaml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestPack_ChainedCrossFileAliases(t *testing.T) {
	fileChain := map[string]string{
		"a.yml": "d: &p {x: 1}\n",
		"b.yml": "e: &q {u: *p}\n",
		"c.yml": "f: *q\n",
	}
	twoLevel := map[string]string{
		"a.yml": "d: &p {x: 1}\n",
		"b.yml": "e: *p\n",
	}
	reverseChain := map[string]string{
		"a-use.yml":  "f: *q\n",
		"b-mid.yml":  "e: &q {u: *p}\n",
		"c-base.yml": "d: &p {x: 1}\n",
	}
	folderChain := map[string]string{
		"team/a.yml": "d: &p {x: 1}\n",
		"team/b.yml": "e: &q {u: *p}\n",
		"team/c.yml": "f: *q\n",
	}
	splitFolders := map[string]string{
		"aa/a.yml": "d: &p {x: 1}\n",
		"bb/b.yml": "e: &q {u: *p}\n",
		"cc/c.yml": "f: *q\n",
	}

	assertResolved := func(t *testing.T, dir string, scope fyaml.AnchorScope, preserveYAML bool) {
		t.Helper()
		for _, mode := range []fyaml.Mode{fyaml.ModeCanonical, fyaml.ModePreserve} {
			for _, format := range []fyaml.Format{fyaml.FormatYAML, fyaml.FormatJSON} {
				if mode == fyaml.ModePreserve && format == fyaml.FormatYAML && !preserveYAML {
					continue
				}
				got, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
					Dir: dir, Anchors: scope, Mode: mode, Format: format,
				})
				if err != nil {
					t.Fatalf("%s %s %s: %v", scope, mode, format, err)
				}
				text := string(got)
				if strings.Contains(text, "null") {
					t.Fatalf("%s %s %s wrote null for a chained alias:\n%s", scope, mode, format, text)
				}
				if format == fyaml.FormatJSON && !strings.Contains(text, `"x"`) {
					t.Fatalf("%s %s %s lost the chained value:\n%s", scope, mode, format, text)
				}
			}
		}
		canon, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Anchors: scope, Mode: fyaml.ModeCanonical})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(canon), "x: 1") {
			t.Fatalf("canonical output missing x: 1:\n%s", canon)
		}
	}

	t.Run("two-level files", func(t *testing.T) {
		assertResolved(t, createTestDir(t, twoLevel), fyaml.AnchorsGlobal, true)
	})
	t.Run("three-level files", func(t *testing.T) {
		assertResolved(t, createTestDir(t, fileChain), fyaml.AnchorsGlobal, true)
	})
	t.Run("three-level reverse names", func(t *testing.T) {
		// Canonical and JSON still expand the chain. Preserve YAML requires
		// the anchor to pack before the alias, which these names do not.
		assertResolved(t, createTestDir(t, reverseChain), fyaml.AnchorsGlobal, false)
	})
	t.Run("three-level folder scope", func(t *testing.T) {
		assertResolved(t, createTestDir(t, folderChain), fyaml.AnchorsFolder, true)
	})
	t.Run("two-level folders", func(t *testing.T) {
		dir := createTestDir(t, map[string]string{
			"team/a.yml": "d: &p {x: 1}\n",
			"team/b.yml": "e: *p\n",
		})
		assertResolved(t, dir, fyaml.AnchorsFolder, true)
	})
	t.Run("split folders need global", func(t *testing.T) {
		dir := createTestDir(t, splitFolders)
		assertResolved(t, dir, fyaml.AnchorsGlobal, true)
		_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Anchors: fyaml.AnchorsFolder})
		if err == nil || !strings.Contains(err.Error(), "unknown anchor") {
			t.Fatalf("folder scope error = %v, want unknown anchor", err)
		}
	})
	t.Run("document and file scopes reject cross-file aliases", func(t *testing.T) {
		dir := createTestDir(t, fileChain)
		for _, scope := range []fyaml.AnchorScope{fyaml.AnchorsDocument, fyaml.AnchorsFile} {
			_, err := fyaml.Pack(context.Background(), fyaml.PackOptions{Dir: dir, Anchors: scope})
			if err == nil || !strings.Contains(err.Error(), "unknown anchor") {
				t.Fatalf("%s error = %v, want unknown anchor", scope, err)
			}
		}
	})
}
