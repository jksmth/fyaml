package filetree

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// includeAnchorTree is the #135 layout: the fragment that aliases an anchor
// lives outside the pack directory and is reached only through !include.
// Chroot is the parent of pack, so the include is allowed and the fragment
// is not itself a packed file.
func includeAnchorTree(t *testing.T, files map[string]string) (root, pack string) {
	t.Helper()
	root = createTestDir(t, files, nil)
	return root, filepath.Join(root, "pack")
}

func includeAnchorOpts(t *testing.T, root, pack string, anchors bool, mode Mode) *Options {
	t.Helper()
	absRoot, err := filepath.Abs(root)
	assertNoError(t, err)
	absPack, err := filepath.Abs(pack)
	assertNoError(t, err)
	return &Options{
		EnableIncludes: true,
		Anchors:        anchorScopeFlag(anchors),
		Chroot:         absRoot,
		PackDir:        absPack,
		Mode:           mode,
	}
}

func assertTimeout(t *testing.T, m map[interface{}]interface{}, keys ...string) {
	t.Helper()
	cur := m
	for _, key := range keys {
		cur = getNestedMap(t, cur, key)
	}
	if cur["timeout"] != 30 {
		t.Errorf("timeout at %v = %v, want 30", keys, cur["timeout"])
	}
}

func assertUsedAnchor(t *testing.T, opts *Options, name string) {
	t.Helper()
	if opts.anchorPlugin == nil || !reflect.DeepEqual(opts.anchorPlugin.Used(), []string{name}) {
		used := []string(nil)
		if opts.anchorPlugin != nil {
			used = opts.anchorPlugin.Used()
		}
		t.Fatalf("Used = %v, want [%s]", used, name)
	}
}

// TestIncludeFragment_CrossFileAnchor is the #135 repro. piece.yml is not packed.
// Its *shared alias resolves when anchors are enabled and fails without them.
func TestIncludeFragment_CrossFileAnchor(t *testing.T) {
	root, pack := includeAnchorTree(t, map[string]string{
		"outside/piece.yml": "piece:\n  value: *shared\n",
		"pack/defs.yml":     "shared: &shared\n  timeout: 30\n",
		"pack/app.yml":      "app:\n  config: !include ../outside/piece.yml\n",
	})

	t.Run("anchors on", func(t *testing.T) {
		for _, mode := range []Mode{ModeCanonical, ModePreserve} {
			t.Run(string(mode), func(t *testing.T) {
				opts := includeAnchorOpts(t, root, pack, true, mode)
				tree, err := NewTree(pack)
				assertNoError(t, err)
				result, err := tree.Marshal(opts)
				assertNoError(t, err)

				if mode == ModeCanonical {
					got := asMapShared(t, result)
					app := getNestedMap(t, got, "app")
					config := getNestedMap(t, app, "config")
					assertTimeout(t, config, "piece", "value")
					assertTimeout(t, got, "shared")
					if _, packed := got["piece"]; packed {
						t.Errorf("included file was packed as its own key: %#v", got["piece"])
					}
					assertUsedAnchor(t, opts, "shared")
					return
				}

				out := dumpNode(t, result)
				if !strings.Contains(out, "*shared") || !strings.Contains(out, "&shared") {
					t.Fatalf("preserve output missing alias or anchor:\n%s", out)
				}
				assertUsedAnchor(t, opts, "shared")
			})
		}
	})

	t.Run("anchors off", func(t *testing.T) {
		opts := includeAnchorOpts(t, root, pack, false, ModeCanonical)
		_, err := packMap(t, pack, opts)
		assertErrorContains(t, err, `unknown anchor "shared"`)
		assertErrorContains(t, err, "piece.yml")
		if strings.Contains(err.Error(), "YAML/JSON syntax error") || strings.Contains(err.Error(), "failed to parse YAML/JSON") {
			t.Fatalf("unknown anchor kept a parse prefix: %v", err)
		}
	})
}

func TestIncludeFragment_Nested(t *testing.T) {
	// The alias is two includes deep, and the inner file also has a local anchor.
	root, pack := includeAnchorTree(t, map[string]string{
		"outside/inner.yml": "local: &local\n  n: 1\ncross: *shared\nalso: *local\n",
		"outside/outer.yml": "outer: !include inner.yml\n",
		"pack/defs.yml":     "shared: &shared\n  timeout: 30\n",
		"pack/app.yml":      "app: !include ../outside/outer.yml\n",
	})

	opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
	got, err := packMap(t, pack, opts)
	assertNoError(t, err)

	app := getNestedMap(t, got, "app")
	outer := getNestedMap(t, app, "outer")
	assertTimeout(t, outer, "cross")
	local := getNestedMap(t, outer, "local")
	if local["n"] != 1 {
		t.Errorf("local.n = %v, want 1", local["n"])
	}
	also := getNestedMap(t, outer, "also")
	if also["n"] != 1 {
		t.Errorf("also.n = %v, want the local anchor", also["n"])
	}
	assertUsedAnchor(t, opts, "shared")
}

func TestIncludeFragment_AnchorDefinedInInclude(t *testing.T) {
	// The other direction: &shared is defined only in the included file.
	// a-uses.yml sorts first, so collection must retry after the include is expanded.
	root, pack := includeAnchorTree(t, map[string]string{
		"outside/piece.yml": "shared: &shared\n  timeout: 30\n",
		"pack/a-uses.yml":   "got: *shared\n",
		"pack/b-app.yml":    "app: !include ../outside/piece.yml\n",
	})

	opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
	got, err := packMap(t, pack, opts)
	assertNoError(t, err)

	assertTimeout(t, got, "got")
	app := getNestedMap(t, got, "app")
	assertTimeout(t, app, "shared")
	assertUsedAnchor(t, opts, "shared")
}

func TestIncludeFragment_CommentPrelude(t *testing.T) {
	// A comment, blank line, or %YAML directive before --- stays in place
	// when the file also includes a fragment that aliases a cross-file anchor.
	tests := []struct {
		name    string
		app     string
		piece   string
		comment string
	}{
		{
			name:    "comment before document start",
			app:     "# Copyright 2026 Example\n---\nname: svc\nconfig: !include ../outside/piece.yml\n",
			piece:   "# fragment header\n---\nvalue: *shared\n",
			comment: "# Copyright 2026 Example",
		},
		{
			name:  "blank line before document start",
			app:   "\n---\nname: svc\nconfig: !include ../outside/piece.yml\n",
			piece: "\n---\nvalue: *shared\n",
		},
		{
			name:  "yaml directive before document start",
			app:   "%YAML 1.1\n---\nname: svc\nconfig: !include ../outside/piece.yml\n",
			piece: "%YAML 1.1\n---\nvalue: *shared\n",
		},
		{
			name:    "header comment without document start",
			app:     "# Copyright 2026 Example\nname: svc\nconfig: !include ../outside/piece.yml\n",
			piece:   "# fragment header\nvalue: *shared\n",
			comment: "# Copyright 2026 Example",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, pack := includeAnchorTree(t, map[string]string{
				"outside/piece.yml": tt.piece,
				"pack/defs.yml":     "defaults: &shared\n  timeout: 30\n",
				"pack/app.yml":      tt.app,
			})
			for _, mode := range []Mode{ModeCanonical, ModePreserve} {
				t.Run(string(mode), func(t *testing.T) {
					opts := includeAnchorOpts(t, root, pack, true, mode)
					tree, err := NewTree(pack)
					assertNoError(t, err)
					result, err := tree.Marshal(opts)
					assertNoError(t, err)

					if mode == ModeCanonical {
						got := asMapShared(t, result)
						if got["name"] != "svc" {
							t.Errorf("name = %v", got["name"])
						}
						assertTimeout(t, got, "config", "value")
						assertUsedAnchor(t, opts, "shared")
						return
					}

					out := dumpNode(t, result)
					if !strings.Contains(out, "name: svc") || !strings.Contains(out, "*shared") {
						t.Fatalf("preserve output missing name or alias:\n%s", out)
					}
					if tt.comment != "" && !strings.Contains(out, tt.comment) {
						t.Fatalf("preserve output missing %q:\n%s", tt.comment, out)
					}
					if strings.Contains(tt.piece, "# fragment header") && !strings.Contains(out, "# fragment header") {
						t.Fatalf("preserve output missing included prelude:\n%s", out)
					}
					assertUsedAnchor(t, opts, "shared")
				})
			}
		})
	}
}

func TestIncludeFragment_UnknownAnchorAndBadInclude(t *testing.T) {
	t.Run("unknown anchor with anchors on", func(t *testing.T) {
		root, pack := includeAnchorTree(t, map[string]string{
			"outside/piece.yml": "value: *missing\n",
			"pack/defs.yml":     "shared: &shared\n  timeout: 30\n",
			"pack/app.yml":      "app: !include ../outside/piece.yml\n",
		})
		opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
		_, err := packMap(t, pack, opts)
		assertErrorContains(t, err, `unknown anchor "missing"`)
		assertErrorContains(t, err, "piece.yml")
	})

	t.Run("invalid include names the file", func(t *testing.T) {
		root, pack := includeAnchorTree(t, map[string]string{
			"outside/piece.yml": "key: [unclosed\n",
			"pack/defs.yml":     "shared: &shared\n  timeout: 30\n",
			"pack/app.yml":      "app: !include ../outside/piece.yml\n",
		})
		opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
		_, err := packMap(t, pack, opts)
		assertErrorContains(t, err, "failed to parse YAML/JSON in ../outside/piece.yml")
	})
}

func TestIncludeFragment_ChrootCycleAndDottedName(t *testing.T) {
	t.Run("parent path escapes chroot", func(t *testing.T) {
		root, pack := includeAnchorTree(t, map[string]string{
			"pack/defs.yml": "shared: &shared\n  timeout: 30\n",
			"pack/app.yml":  "app: !include ../../nope.yml\n",
		})
		opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
		_, err := packMap(t, pack, opts)
		assertErrorContains(t, err, "escapes chroot boundary")
	})

	t.Run("cycle names the chain", func(t *testing.T) {
		root, pack := includeAnchorTree(t, map[string]string{
			"outside/a.yml": "b: !include ../pack/app.yml\n",
			"pack/defs.yml": "shared: &shared\n  timeout: 30\n",
			"pack/app.yml":  "a: !include ../outside/a.yml\n",
		})
		opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
		_, err := packMap(t, pack, opts)
		assertErrorContains(t, err, "include cycle detected: app.yml -> ../outside/a.yml -> app.yml")
	})

	t.Run("dotted filename is not a parent escape", func(t *testing.T) {
		root, pack := includeAnchorTree(t, map[string]string{
			"outside/..hidden.yml": "hidden: *shared\n",
			"pack/defs.yml":        "shared: &shared\n  timeout: 30\n",
			"pack/app.yml":         "app: !include ../outside/..hidden.yml\n",
		})
		opts := includeAnchorOpts(t, root, pack, true, ModeCanonical)
		got, err := packMap(t, pack, opts)
		assertNoError(t, err)
		app := getNestedMap(t, got, "app")
		assertTimeout(t, app, "hidden")
		assertUsedAnchor(t, opts, "shared")
	})
}
