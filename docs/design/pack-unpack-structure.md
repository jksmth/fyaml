# Pack and unpack structure plan

This is a plan for review. It does not change behaviour, tests, goldens, or the public API.

Pack and unpack should be peers. Today pack lives inside `internal/filetree`, and unpack lives in the root package as `unpack_*.go`. The target is two pipeline packages, one slim shared YAML core, and a thin root API.

This plan is against `main` at `6c765ee`, after #241 and #242.

Jake approved the plan with these decisions:

1. Keep the shared package name `internal/filetree`, slimmed to the shared core. Do not rename it to `internal/yaml`.
2. `internal/unpack` imports `internal/pack` directly for the self-check. Pack must never import unpack.
3. Keep a handful of files per package, grouped by job, and keep each source file at or under about 700 lines. Split pack resolve from marshal. Split pack anchors if that file lands well over 700 lines. Unpack planning may split into `plan.go` and `names.go` if that reads better.

## Target layout

- `internal/pack`: load the folder tree, resolve includes and anchors, merge, marshal, output modes.
- `internal/unpack`: decode one file, plan the split, render, self-check, write, and the dry-run views.
- Shared core: YAML decode and encode, version handling, derived keys, name rules, include detection, path sort.
- Root package: thin public API over pack and unpack, like `fyaml.go` today.

Few files per package, grouped by job. About 3 to 6 source files, not one file per tiny concern.

Unpack still has the stages decode, plan, render, self-check, write, and views. Those stages live in a few files, not one file each. Pack is grouped the same way.

### Shared package name

The shared core stays `internal/filetree`. The name is older than the slim package, but a rename would churn every import for no behaviour gain. After the move, `filetree` means decode, encode, canonical rewrite, tags, YAML version, derived keys, path sort, YAML and `@` and dot names, and include detection.

### Self-check and imports

Unpack self-check must pack through the real pack path.

`internal/unpack` will import `internal/pack` and call pack’s internal pack function. The root `Pack` wrapper calls the same function. Unpack does not copy pack, and it does not call root `Pack`.

That import is one way: unpack to pack. Pack must not import unpack. There is no cycle.

The approved choice is the direct import. Unpack does not take a pack function from the root.

## Import graph

```
root
  -> internal/pack
  -> internal/unpack
  -> internal/filetree

internal/unpack
  -> internal/pack
  -> internal/filetree
  -> internal/logger

internal/pack
  -> internal/filetree
  -> internal/include
  -> internal/logger

internal/filetree
  -> internal/logger
  -> internal/yamldirective

internal/include
  -> internal/yamldirective

internal/cli
  -> root
```

`internal/cli` keeps calling the public `Pack` and `Unpack`. Pack error types that CLI matches today, such as `ReservedTagError`, move with their code. CLI can keep matching them through the root if the root re-exports nothing new: those types are already returned from `Pack`. CLI may import `internal/pack` for `errors.As`, the same way it imports `filetree` today. That is not a public API change.

No package imports the root except CLI and tests.

## 1. Inventory today

Line counts are from `main` at `d340763`. Tests are listed in section 3.

### Root pack and shared API

| File | Lines | Mark |
| --- | ---: | --- |
| `fyaml.go` | 418 | pack-only pipeline wrapper, plus `Check` |
| `options.go` | 293 | pack-only public options |
| `errors.go` | 84 | shared sentinels for pack and unpack |
| `logger.go` | 28 | shared |
| `doc.go` | 78 | shared public docs |

### Root unpack

| File | Lines | Mark |
| --- | ---: | --- |
| `unpack.go` | 406 | unpack-only, mixed with the public API |
| `unpack_plan.go` | 556 | unpack-only |
| `unpack_render.go` | 463 | unpack-only |
| `unpack_reason.go` | 225 | unpack-only |
| `unpack_path.go` | 156 | unpack-only |
| `unpack_nfc.go` | 70 | unpack-only |

Root unpack total: 1,876 lines.

### `internal/filetree` source

| File | Lines | Mark | Why |
| --- | ---: | --- | --- |
| `filetree.go` | 253 | mixed | folder walk is pack-only; `PathLess`, YAML names, `@` names, `KeyFromFileName` are shared |
| `symlink.go` | 219 | pack-only | pack symlink rules |
| `same_name.go` | 58 | pack-only | same-name file warnings |
| `parse.go` | 371 | pack-only | parse files from the tree, includes |
| `marshal.go` | 197 | pack-only | marshal the folder tree |
| `marshal_node.go` | 219 | mixed | marshal and merge are pack-only; `DerivedKey` is shared |
| `folder_key.go` | 203 | pack-only | folder and file key clash |
| `preserve_merge.go` | 328 | pack-only | preserve-mode merge |
| `resolve.go` | 328 | pack-only | resolve aliases and `<<` while packing |
| `anchors.go` | 502 | pack-only | cross-file anchors |
| `anchor_plugin.go` | 187 | pack-only | anchor scopes |
| `anchor_hint.go` | 261 | pack-only | unknown-alias hints |
| `include_warn.go` | 68 | mixed | `HasInclude` is shared; disabled-include warnings are pack-only |
| `decode.go` | 72 | shared | `DecodeDocuments` |
| `encode.go` | 363 | shared | YAML and JSON encode, duplicate keys, packed YAML check |
| `canonical.go` | 309 | shared | canonical rewrite used by encode |
| `tags.go` | 200 | shared | custom tags on encode and resolve |
| `yamlversion.go` | 198 | shared | YAML 1.1 and 1.2 reading |

Filetree source total: 4,336 lines. Pack-only about 2,907. Shared about 1,142. Mixed 540, of which only the name helpers, `DerivedKey`, and `HasInclude` stay shared.

### Other pack modules

| File | Lines | Mark |
| --- | ---: | --- |
| `internal/include/include.go` | 765 | pack-only |
| `internal/yamldirective/directive.go` | 85 | shared decode helper |
| `internal/logger/logger.go` | 55 | shared |
| `internal/cli/pack.go` | 125 | pack CLI, stays |
| `internal/cli/unpack.go` | 81 | unpack CLI, stays |

## 2. Target files

Estimates are source lines after a pure move and a later grouping. Tests are extra.

### Root

| File | Lines | Job |
| --- | ---: | --- |
| `fyaml.go` | ~80 | thin `Pack` and `Check` wrapper |
| `unpack.go` | ~220 | public unpack types and thin `Unpack` wrapper |
| `options.go` | 293 | public pack options, unchanged |
| `errors.go` | 84 | public sentinels, unchanged |
| `logger.go` | 28 | public logger, unchanged |
| `doc.go` | 78 | package docs, unchanged |

Public API stays exactly as it is. After the move, `go doc -all .` must match today’s dump, apart from doc-comment wording if any.

### `internal/pack`

Six or seven source files. No source file much over 700 lines.

| File | Lines | Job |
| --- | ---: | --- |
| `pack.go` | ~280 | pack pipeline: options in, bytes out, empty output, preserve read-back check |
| `tree.go` | ~530 | load the folder tree, symlinks, same-name warnings |
| `parse.go` | ~450 | parse files, includes, disabled-include warnings |
| `anchors.go` | ~500 | cross-file anchors |
| `anchor_scope.go` | ~450 | anchor scopes and alias hints, if the combined anchors file would pass about 700 lines |
| `resolve.go` | ~660 | resolve aliases and `<<`, preserve merge |
| `marshal.go` | ~620 | folder marshal, merge, folder keys |

`internal/include` stays its own package. Pack calls it. It is not merged into pack in this plan.

### `internal/unpack`

Five source files. Stages stay visible inside those files. No source file much over 700 lines.

| File | Lines | Job |
| --- | ---: | --- |
| `unpack.go` | ~220 | decode the input, then run plan, render, self-check, write |
| `plan.go` | ~560 | `--split` paths, plan, alias retry |
| `names.go` | ~400 | name rules, stay reasons, Unicode folding |
| `render.go` | ~400 | render planned files, self-check through pack, summary and tree views |
| `write.go` | ~160 | destination checks and safe write |

Decode lives in `unpack.go` because it is the front of the pipeline, not a separate package concern. Views live with render because they print the plan and do not decide it. Planning is split from name rules because one `plan.go` would land near 950 lines.

### `internal/filetree`

The slim shared core. Existing shared files stay. Mixed helpers move into this package. No rename.

| File | Lines | Job |
| --- | ---: | --- |
| `decode.go` | ~80 | decode documents |
| `yamlversion.go` | ~200 | YAML 1.1 and 1.2 reading |
| `encode.go` | ~370 | encode YAML and JSON, duplicate keys, packed YAML check |
| `canonical.go` | ~310 | canonical rewrite used by encode |
| `tags.go` | ~200 | custom tags on encode |
| `names.go` | ~160 | derived keys, path sort, YAML and `@` and dot names, include detection |

`Options` used by encode stay in `internal/filetree` if both pack and unpack need the encode settings. Pack pipeline options stay in `internal/pack`.

## 3. Where tests go

Public contract and golden tests stay at the root. Internal tests move with their code. No current test is deleted.

### Stay at the root

Pack contract tests:

- `fyaml_test.go`, `example_test.go`, `options_test.go`, `logger_test.go`
- `anchors_scope_test.go`, `binary_test.go`, `canonical_merge_test.go`, `chained_anchors_test.go`
- `custom_tags_test.go`, `empty_include_test.go`, `float_normalize_test.go`, `folder_key_test.go`
- `include_error_test.go`, `json_keys_test.go`, `json_nonfinite_test.go`, `merge_warn_test.go`
- `preserve_duplicate_test.go`, `preserve_keys_test.go`, `preserve_merge_test.go`, `preserve_tags_test.go`
- `root_include_test.go`, `symlink_test.go`, `values_test.go`, `yaml_version_test.go`

Unpack contract tests:

- `unpack_api_test.go`
- `unpack_test.go`, including goldens, except the two self-check hook tests
- a thin `unpack_fs_test.go` that only checks `errors.Is` for the three destination sentinels through public `Unpack`

CLI tests stay in `internal/cli`. Include tests stay in `internal/include`.

### Move to `internal/unpack`

- `unpack_path_test.go` -> `path` tests in `plan.go`’s test file, or `plan_test.go`
- `unpack_plan_test.go` -> `plan_test.go`
- writer cases from `unpack_fs_test.go` -> `write_test.go`
- `TestUnpack_SelfCheckFailureHook` and `TestUnpack_CanceledDuringSelfCheck` -> `render_test.go`
- Windows name test from `unpack_path_test.go` -> `plan_test.go`

Keep `//go:build unix` on any test that already has it. Today’s unpack fs tests do not use that tag. Symlink tests that skip when links are unavailable keep that skip.

### Move to `internal/pack`

- `filetree_test.go`, `symlink_test.go`, `symlink_unix_test.go`, `same_name_test.go`
- `parse_test.go`, `marshal_test.go`, `marshal_node_test.go`
- `folder_key_test.go`, `preserve_merge_test.go`, `resolve_test.go`
- `anchors_test.go`, `anchors_scope_test.go`, `anchor_plugin_test.go`, `anchor_hint_test.go`
- `include_anchors_test.go`, `include_warn_test.go`
- `canonical_test.go` stays with pack if those tests marshal a folder tree. Pure encode cases can stay in filetree, in a tidy commit, not in the move.

### Stay in `internal/filetree`

- `encode_test.go`, `float_test.go`, `tags_test.go`
- `yamlversion_test.go`, `derived_key_test.go`
- `include_test.go` for `HasInclude`

Shared helpers used by both root unpack tests and internal unpack tests live in one test helper package. They are not copied.

## 4. Migration order

Each commit keeps `go test ./...` green. No behaviour change. Pure moves are separate from tidy-up.

1. Add this plan only.
2. Move unpack engine files into `internal/unpack` with as little rewriting as possible. Root `unpack.go` becomes a thin wrapper. Public unpack tests still pass.
3. Move unpack internal tests with that code. Keep goldens and `errors.Is` tests at the root.
4. Move pack-only filetree source into `internal/pack`. Pack still calls the remaining shared filetree package. Root `Pack` still wraps the same pipeline.
5. Move pack-only filetree tests into `internal/pack`.
6. Slim `internal/filetree` to the shared core. Move mixed helpers into it. Update imports. No logic change. Do not rename the package.
7. Thin root `fyaml.go` so it only converts public options and calls `internal/pack`. Point unpack self-check at `internal/pack`.
8. Group unpack into the five target files. Same functions, fewer files.
9. Group pack into the target files, with resolve split from marshal and anchors split if needed. Same functions, fewer files.
10. Only after that, tidy names or split a mixed function. Do not tidy in a move commit.

Until pack exists, unpack self-check may call pack through a function passed in from the root, so commit 2 stays green. After both peers exist, unpack imports `internal/pack` directly.

## 5. Problems this move fixes

### Unpack, short

1. The root owns the unpack engine. The move fixes this.
2. `unpack_render.go` renders, views, self-checks, and writes. Grouping into `render.go` and `write.go` fixes the file split. Further tidy of mixed functions is a follow-up.
3. Planning calls render helpers, and `planUnpack` re-plans in an alias loop. The move does not fix this. Follow-up.
4. `Unpack`, `finishUnpack`, `planMap`, `planChild`, and `loadUnpackDocument` each do several jobs. Follow-up.
5. Empty root, root-tag fallback, and folder fallback were patched onto the planner. Follow-up. Behaviour stays.
6. Unpack uses filetree helpers, then calls root `Pack` for the self-check. The peer layout fixes ownership: unpack calls pack, both call filetree.
7. Public unpack types are also the planner’s types. The thin wrapper can convert. That conversion can land with the move.
8. `unpack_` prefixes, `writeTree` versus `writeUnpackTree`, and `unpack_nfc.go` as a 70-line file. Grouping fixes this.
9. List-form paths parse and then always fail. Near-dead fallbacks stay until a later commit proves a replacement test. Not deleted in the move.
10. `unpack.go` mixes the public API with decode and dest checks. The move fixes this.

### Pack, similar

1. `internal/filetree` is the pack pipeline and the YAML core in one package. The peer layout fixes this.
2. Root `fyaml.go` still owns pack post-checks: preserve read-back, duplicate anchors, empty output. Those belong in `internal/pack`. The thin wrapper commit fixes this.
3. Filetree has 18 source files. Grouping pack into its target files and slimming filetree fixes this, in tidy commits after the move.
4. `marshal_node.go`, `filetree.go`, and `include_warn.go` mix shared helpers with pack work. The move must split those helpers into the slim filetree core. That split is part of making the shared core, and it should be its own commit.
5. CLI matches pack errors by importing `filetree`. After the move those types live in pack or filetree. Follow-up only if CLI imports need a tidy.
6. Package comments still say filetree is filesystem traversal for packing. Slimming filetree and adding the pack package fix the comment. The package name stays `filetree`.

## 6. Risks and 2.x

Risks:

- A large move can hide a behaviour change. Keep move commits mechanical, and run `go test ./...` on each.
- `internal/unpack` importing `internal/pack` is safe only while pack never imports unpack.
- Splitting mixed files can drop an unexported helper. Move first, split later.
- Root tests import `filetree.DecodeDocuments` today. Those imports must follow the shared package.
- `#241` just changed aliases and duplicate keys. Do not tidy pack logic in this work.
- Windows must still compile. Keep existing build tags and skips.

Leave for 2.x:

- list splitting
- changing golden summary or tree wording
- relaxing unpack self-check
- deleting a public contract test because an internal test exists
- merging `internal/include` into pack
- rewriting pack merge or anchors

This restructure makes no public API change; that is how it is proven safe. Any API change goes in its own small PR on main before release PR #192.

## Review notes

Approved:

1. Keep the shared package name `internal/filetree`.
2. Unpack self-check imports `internal/pack` and calls the real pack path.
3. Keep files grouped by job, and keep each source file at or under about 700 lines.
4. Move commits stay separate from grouping and tidy-up.
