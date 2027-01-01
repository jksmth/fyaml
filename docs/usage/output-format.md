# Output Format

## Values as written

Canonical YAML keeps each scalar as it was written. `0755`, `1.10`, `2026-12-31`, `0x10`, `~`, `yes` and `.inf` stay in that form, and a quoted string keeps its quotes. Keys are still sorted, files are still merged, and comments are still dropped. A YAML 1.1 boolean that fyaml read as a boolean is written as `true` or `false`, because the packed file has no `%YAML` header and a YAML 1.2 reader would otherwise see a string. See [YAML version](#yaml-version).

```yaml
permissions: 0755
ratio: 1.10
released: 2026-12-31
legacy: yes
quoted: "yes"
```

`--normalize-values` writes the resolved value instead, which is the spelling earlier versions used: `0755` becomes `493`, `1.10` becomes `1.1`, a date becomes a timestamp, and quotes stay only where the value needs them. A float keeps a float spelling, so `1.0` stays `1.0` and `1e3` becomes `1000.0`. `--normalize-values` cannot be used with `--mode preserve`. JSON output always converts scalar values to JSON types. JSON keys stay as written by default, and `--normalize-values` writes each key with the same spelling canonical YAML uses.

`--quote` chooses the quotes fyaml adds. The default is `single`. By default that is only for keys fyaml creates from file names, such as `no.yml`. With `--normalize-values`, `--quote` also styles the quotes written for normalized strings. Quotes already in the input stay as written unless values are normalized. `--quote legacy` and `--quote double` restore the other quote styles.

A file or directory name cannot carry quotes of its own, so both canonical and preserve mode quote a derived key such as `no` that YAML would read as something other than a string. Authored keys inside files stay as written in preserve mode.

Duplicate and merged keys are still compared by resolved value: `0x10` and `16` are the same key, and `1` and `"1"` are different keys. When equal keys written differently merge across files, the first file's spelling stays and the later value wins. When they appear in one file, the later spelling wins. Canonical mode sorts keys by resolved value, so `0x10` sorts as `16`, while the key text stays as written.

Block and folded scalars keep their style. The parser folds a plain multi-line scalar to one line, and a double-quoted escape such as `"\u00e9"` is stored as the character it names, so those original spellings are not recovered. An empty value stays empty and still means null.

Core tags such as `!!str` and `!!int` stay on the scalar. Collection tags `!!map` and `!!seq`, and the bare `!` on a map or list, are written as ordinary blocks, the same as before.

## YAML (Default)

Default output is YAML:

```bash
fyaml
```

YAML output uses standard YAML formatting with 2-space indentation by default. You can customize the indent using the `--indent` flag. YAML indent must be 2-9.

Block sequences are compact by default: the `-` lines up with the key. `--indent-lists` indents those sequences under the key. `--compact-sequences` is an alias with inverted values (`--compact-sequences=false` is `--indent-lists`). These style options apply in both canonical and preserve mode, the same way `--indent` already does. JSON output ignores them.

```yaml
# Default
items:
- name: first

# --indent-lists
items:
  - name: first
```

```bash
# Use 4-space indent
fyaml --indent 4
```

Long plain scalars stay on one line by default. `--line-width N` wraps them at N columns when N is greater than 0:

```bash
# Wrap at 80 columns
fyaml --line-width 80
```

`0` (the default) and any negative value leave scalars unwrapped:

```bash
fyaml --line-width 0
fyaml --line-width -1
```

## JSON

Output JSON using the `--format` flag:

```bash
fyaml --format json
```

JSON output is formatted with 2-space indentation by default. You can customize the indent using the `--indent` flag. JSON indent must be 1 or more.

```bash
# Use 4-space indent for JSON
fyaml --format json --indent 4
```

`--line-width` does not affect JSON. `encoding/json` writes each string on one line. Passing the flag with `--format json` is accepted and ignored, the same way `--quote` and `--indent-lists` apply only to YAML.

JSON has no infinity or NaN, so a value that resolves to either is an error that names the value as written and its file, line, and column; mapping keys still become strings, the same as other non-string keys. By default a JSON key is the source text of the scalar, so `0x10` stays `"0x10"` and `~` stays `"~"`; `--normalize-values` writes the canonical YAML spelling instead.

## Binary Data

`!!binary` values stay tagged binary in both canonical and preserve YAML. The tag and the original base64 text are kept, including when the decoded bytes are valid UTF-8. The tag may also be written as `tag:yaml.org,2002:binary`.

JSON has no binary type. Both modes write the base64 text as a JSON string. Line breaks and other whitespace in a block scalar (`!!binary |`) are removed so the string is valid base64.

```yaml
blob: !!binary aGVsbG8=
```

```json
{
  "blob": "aGVsbG8="
}
```

## Custom Tags

Custom tags are tags other than the core ones listed at the end of this section. Examples are `!Ref`, `!vault`, `!<tag:example.com,2000:x>`, `!!set` and `!!omap`. fyaml processes only its own `!include` and `!include-text`, and keeps every other custom tag in YAML:

```yaml
BucketName: !Ref BucketParam
Policy: !Sub "${Prefix}-policy"
```

In canonical mode, the text and quotes of every scalar stay as written, including a scalar with a custom tag. Only the program that reads a custom tag knows whether `!Ref 12` and `!Ref "12"` differ. Maps and lists with a custom tag are laid out like any other: map keys are sorted, and list order is kept, so `!!omap` entries stay in order. `--normalize-values` rewrites untagged scalars and core-tagged scalars, and still leaves custom-tagged scalars as written.

Tags starting with `!!` are written in that short form, even if the input has the full `!<tag:yaml.org,2002:set>`.

Some YAML parsers reject tags they don't know, for example PyYAML's `safe_load`.

**JSON output:** JSON has no tags. Both modes drop them, keep the values, and print a warning with the file, line and column where each tag is written:

```
[WARN] !Ref at Resources/Bucket.yml:3:15 was dropped because JSON has no tags
```

A tag is reported once even if aliases or includes repeat its value. A tag on a value that a later file replaces is not reported. A scalar with a custom tag becomes a JSON string, so `!Ref 12` is `"12"`.

**Merging:**

- A value that replaces another brings its own tag, or none.
- When two maps are merged, the result has the later map's tag. If the later map has no custom tag, the earlier one stays. If the two maps, or the same key, have different custom tags, fyaml warns and the later tag wins: `[WARN] tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1`.
- A tag on the top-level map of a file goes to the map that the file fills: `!Role` at the top of `roles/admin.yml` tags the value of `admin`. In an `@` file or a root-level file, that is the parent map.
- A tag does not make a different key. `!x a` and `a` are duplicates in one map, and are merged across files. The merged key follows the same rule as merged maps.
- A YAML merge (`<<: *base`) copies the entries of `base` with their tags, but not a custom tag on `base` itself. Canonical YAML and JSON warn about this for each `<<`. `base` keeps its tag in YAML. The same warning is given for a tag written directly on the merged map, as in `<<: !Defaults {a: 1}`. Preserve YAML keeps the `<<` and the tag on its source.

Canonical and preserve YAML follow the same tag rules when files, documents, maps and keys are merged.

**Reserved tag:** `!hide` is reserved for a future version of fyaml. Using it anywhere is an error.

**Core tags** are not custom tags. They are `!!str`, `!!int`, `!!float`, `!!bool`, `!!null`, `!!timestamp`, `!!binary`, `!!map`, `!!seq` and `!!merge`. Canonical YAML keeps a core tag on a scalar, as in `!!str 7`. JSON applies the tag and does not write it. `--normalize-values` also applies scalar core tags in YAML and drops them, except for `!!binary`. A core tag on the wrong kind of value, such as `!!str {a: 1}`, is ignored.

## Non-String Map Keys

YAML allows map keys to be non-string types (numbers, booleans, etc.). **fyaml preserves these key types for YAML output** but normalizes them to strings for JSON output (JSON format requirement).

- **YAML output** (both modes): Non-string keys are preserved. For example, `123: value` stays as `123: value`, and `0x10: value` stays as `0x10: value` unless `--normalize-values` is set.
- **JSON output** (both modes): Non-string keys are converted to strings. By default the string is the source text, so `0x10: value` becomes `"0x10": value`. `--normalize-values` uses the canonical YAML spelling, so that key becomes `"16": value`.

**Example:**

```yaml
# Input file
123: "numeric key"
true: "boolean key"
```

**YAML output (canonical or preserve mode):**

```yaml
123: numeric key
true: boolean key
```

**JSON output (canonical or preserve mode):**

```json
{
  "true": "boolean key",
  "123": "numeric key"
}
```

**Sort order:** Canonical YAML and JSON sort booleans and numbers first by value (`false` counts as 0 and `true` as 1), then null, then strings, then dates, then `!!binary` keys. In strings, digits sort by number, so `item2` comes before `item10`. A JSON pack lists keys in the same order as the canonical YAML pack of the same input.

**Keys that become the same JSON string:** Canonical YAML keeps `1` and `1.0` as two keys, including under `--normalize-values`, which writes `1` and `1.0`. JSON does the same, writing `"1"` and `"1.0"`. If two keys would write the same JSON string, fyaml fails instead of dropping a value. That happens for `1` and `"1"` merged across files.

**Merged keys:** In canonical YAML and in JSON, keys that arrive through a merge (`<<: *base`) keep their type, just like keys written in the map itself. `0x10: a` merged into another map is the number `16` there too, not the string `"0x10"`. Canonical YAML and default JSON still write the key as `0x10` unless `--normalize-values` is set.

A plain `<<` is a merge only as a map key. As a value it is the string `"<<"`.

## Empty Output

When no files are found:

- **YAML format**: Returns empty output (0 bytes) - aligns with `yq` behavior
- **JSON format**: Returns `null` - aligns with `jq` behavior

A warning is printed to stderr in both cases.

## Deterministic Output

Both modes are deterministic, making output suitable for version control and comparison. This means you can safely commit the generated output to version control and use the `--check` flag (see [Verify Output Matches Existing File](common-patterns.md#verify-output-matches-existing-file)) in CI to ensure the source files and generated output stay in sync.

## YAML version

`--yaml-version` chooses how files are read: `auto`, `1.1`, or `1.2`. The default is `auto`.

| Setting | What fyaml reads                                                                               |
| ------- | ---------------------------------------------------------------------------------------------- |
| `auto`  | A document that declares `%YAML 1.1` uses YAML 1.1 booleans. Every other document is YAML 1.2. |
| `1.1`   | Every document uses YAML 1.1 booleans, including mapping keys.                                 |
| `1.2`   | Every document is YAML 1.2. `%YAML` headers are ignored.                                       |

YAML 1.1 booleans are the unquoted spellings `y`, `Y`, `yes`, `Yes`, `YES`, `on`, `On`, `ON`, and the matching false forms. Quoted values stay strings. Mapping keys use the same rule, so `yes:` and `on:` in a YAML 1.1 document are the same boolean key.

A mapping key read as a YAML 1.1 boolean still converts, and fyaml warns with the file and line. Values do not produce this warning. The warning is written once for each key where it is written, including in preserve mode and JSON. An alias or a repeated `!include` does not warn again. A GitHub Actions workflow uses `on` as a key:

```yaml
name: CI
on:
  push:
    branches: [main]
```

With `--yaml-version 1.1`, that key is read as boolean `true` and the pack logs:

```
[WARN] key "on" at ci.yml:2:1 is read as boolean true under YAML 1.1
```

The default `auto` leaves that key as the string `on` unless the file declares `%YAML 1.1`. Quote the key (`"on":`) to keep it a string when the document is read as YAML 1.1.

`--convert-booleans` is an alias: true means `--yaml-version 1.1`, and false means `--yaml-version 1.2`. Setting the alias and `--yaml-version` to different values is an error. The alias is not deprecated.

Each `!include` file uses its own `%YAML` header under `auto`. The including file's header does not apply to the included file.

Packed output has no `%YAML` header, so a reader treats it as YAML 1.2. Canonical YAML, `--normalize-values`, and preserve mode all write a boolean that fyaml read as `true` or `false`. JSON writes a real boolean. Preserve mode still keeps comments and key order.

A YAML 1.2 string such as unquoted `yes` or `on` stays as written in default canonical output. A YAML 1.1 reader of that packed file may take those words as booleans. `--normalize-values` quotes them. That keeps the values-as-written rule: fyaml does not rewrite a string that it read as a string.

When a document is read as YAML 1.1, a form that fyaml still reads as a string produces a warning with the file and line. That includes base-60 numbers such as `1:20` and YAML 1.1 timestamps that use a space instead of `T`. The parser already reads `0755` as octal and `0b1010` as binary, so those forms do not warn.

```bash
fyaml --yaml-version auto
fyaml --yaml-version 1.1
fyaml --yaml-version 1.2
```
