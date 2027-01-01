# fyaml Extensions

This document describes extensions to the [FYAML specification](SPECIFICATION.md) implemented by fyaml. These features enhance functionality while maintaining spec compliance.

**Important:** Most extensions are opt-in. File includes are on by default. For spec-compliant usage, use only `.yml` and `.yaml` files with YAML output (default), and turn includes off with `--includes=false`.

## Extension List

1. [JSON Support](#json-support)
2. [File Includes](#file-includes)
3. [Cross-File Anchors](#cross-file-anchors)
4. [Boolean Conversion](#boolean-conversion)
5. [@ Directory Support](#-directory-support)
6. [External File Symlinks](#external-file-symlinks)

---

## JSON Support

**Status:** Extension
**Opt-in:** Via file extension (`.json` files) and `--format json` flag

fyaml accepts `.json` files in addition to `.yml` and `.yaml` files. JSON files are processed the same way as YAML files. The `--format json` flag allows outputting JSON instead of YAML.

**Note:** This extension is not part of the FYAML specification. For spec-compliant behavior, use only `.yml` and `.yaml` files with YAML output (default).

See [docs/usage.md#output-format](docs/usage.md#output-format) and [docs/reference.md#--format--f](docs/reference.md#--format--f) for usage details.

---

## File Includes

**Status:** Extension
**Default:** On. Pass `--includes=false` (library: `Includes: fyaml.IncludesOff`) to turn includes off.

Process include directives to include content from other files. Supports three mechanisms: `!include` (parsed YAML structures), `!include-text` (raw text content), and `<<include()>>` (backward-compatible alias for `!include-text`). Includes stay confined by `--chroot`. A path with a leading `/` resolves from the chroot root; any other path is relative to the including file.

**Note:** This extension is not part of the FYAML specification. Enabling includes by default is a v2 breaking change. With `--includes=false`, include tags and `<<include(file)>>` directives are passed through unchanged. fyaml writes a warning that names the file and says `--includes` is required. The warning covers a directive that is the whole scalar and a directive inside a longer string.

Cyclic `!include` references are detected and reported as an error.

See [docs/usage.md#file-includes](docs/usage.md#file-includes) for complete usage documentation.

---

## Cross-File Anchors

**Status:** Extension
**Default:** `--anchors global`. Use `--anchors document`, `file`, or `folder` to narrow the lookup.

Enable anchor references across different files. When enabled, anchors defined in one file can be referenced as aliases in another file. This enables patterns like defining shared step configurations in one file and referencing them from pipeline files.

**Note:** This extension is not part of the FYAML specification. Standard YAML anchors work within a single document. This extension extends that capability across files. Lookup is local-first, so a local alias still resolves when many files reuse the same name.

See [docs/usage.md#yaml-anchors-and-aliases](docs/usage.md#yaml-anchors-and-aliases) for complete usage documentation.

---

## YAML version

**Status:** Extension
**Default:** `--yaml-version auto`

`--yaml-version auto` reads YAML 1.1 booleans in a document that declares `%YAML 1.1`, and reads every other document as YAML 1.2. `--yaml-version 1.1` reads every document as YAML 1.1. `--yaml-version 1.2` ignores headers. `--convert-booleans` is a command-line alias: true is `1.1`, false is `1.2`.

Quoted values like `"on"` remain strings. Packed YAML writes a boolean that was read as YAML 1.1 as `true` or `false`, because the output has no `%YAML` header. A mapping key read as a YAML 1.1 boolean still converts, and fyaml warns with the file and line. A GitHub Actions `on:` key is the usual case under `--yaml-version 1.1`.

**Note:** This is not part of the FYAML specification. fyaml outputs YAML 1.2, where only `true` and `false` are booleans.

See [docs/usage/output-format.md](docs/usage/output-format.md#yaml-version) for complete usage documentation.

---

## @ Directory Support

**Status:** Extension
**Opt-in:** Via directory naming convention (directories starting with `@`)

Directories starting with `@` merge their contents into the parent directory map, similar to how `@` files work (spec rule 6). The directory name after `@` is ignored (organizational only), and contents merge directly into the parent map.

**Note:** This extension mirrors the behavior of `@` files but applies to directories. It is not part of the FYAML specification.

See [docs/usage.md#-directories](docs/usage.md#-directories) for complete usage documentation, examples, use cases, and edge cases.

---

## External File Symlinks

**Status:** Extension
**Opt-in:** Via `--follow-external-symlinks` flag (library: `PackOptions.FollowExternalSymlinks`)

By default, a file symlink in the pack directory is packed only when its resolved target stays inside that directory. The flag also packs targets outside the directory.

Directory symlinks are never followed. Dangling file symlinks always fail the pack. The flag applies to tree files only and does not change `!include`, `!include-text`, or `<<include()>>`.

See [docs/usage/file-naming.md#symlinks](docs/usage/file-naming.md#symlinks) and [docs/reference.md#symlinks](docs/reference.md#symlinks).

---

## Extension Philosophy

Extensions in fyaml follow these principles:

1. **Opt-in:** Extensions must be explicitly enabled or used (via flags, file extensions, or naming conventions)
2. **Non-breaking:** Extensions do not affect spec-compliant behavior when not used
3. **Well-documented:** All extensions are clearly marked and documented
4. **Enhancement, not replacement:** Extensions enhance functionality without replacing spec behavior

When in doubt, default behavior remains spec-compliant.
