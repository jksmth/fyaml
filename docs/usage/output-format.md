# Output Format

## YAML (Default)

Default output is YAML:

```bash
fyaml
```

YAML output uses standard YAML formatting with 2-space indentation by default. You can customize the indent using the `--indent` flag. YAML indent must be 2-9.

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

`--line-width` does not affect JSON. `encoding/json` writes each string on one line. Passing the flag with `--format json` is accepted and ignored, the same way `--quote` and `--compact-sequences` apply only to YAML.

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

Custom tags are tags other than the core ones listed at the end of this section. Examples are `!Ref`, `!vault`, `!<tag:example.com,2000:x>`, `!!set` and `!!omap`. fyaml processes only its own `!include` and `!include-text`, and keeps every other custom tag in canonical YAML:

```yaml
BucketName: !Ref BucketParam
Policy: !Sub "${Prefix}-policy"
```

In canonical mode, the text and quotes of a scalar with a custom tag also stay as written, because only the program that reads the tag knows whether `!Ref 12` and `!Ref "12"` differ. Maps and lists with a custom tag are laid out like any other: map keys are sorted, and list order is kept, so `!!omap` entries stay in order.

Tags starting with `!!` are written in that short form, even if the input has the full `!<tag:yaml.org,2002:set>`.

Some YAML parsers reject tags they don't know, for example PyYAML's `safe_load`.

**JSON output:** JSON has no tags. Both modes drop them, keep the values, and print a warning with the file, line and column where each tag is written:

```
[WARN] !Ref at Resources/Bucket.yml:3:15 was dropped because JSON has no tags
```

A tag is reported once even if aliases or includes repeat its value. A tag on a value that a later file replaces is not reported. A scalar with a custom tag becomes a JSON string, so `!Ref 12` is `"12"`.

**Merging in canonical mode:**

- A value that replaces another brings its own tag, or none.
- When two maps are merged, the result has the later map's tag. If the later map has no custom tag, the earlier one stays.
- A tag on the top-level map of a file goes to the map that the file fills: `!Role` at the top of `roles/admin.yml` tags the value of `admin`. In an `@` file or a root-level file, that is the parent map.
- A tag does not make a different key. `!x a` and `a` are duplicates in one map, and are merged across files. The merged key follows the same rule as merged maps.
- A YAML merge (`<<: *base`) copies the entries of `base` with their tags, but not a custom tag on `base` itself. Canonical YAML and JSON warn about this for each `<<`. `base` keeps its tag in YAML. The same warning is given for a tag written directly on the merged map, as in `<<: !Defaults {a: 1}`.

Preserve mode YAML also keeps custom tags, with two exceptions: it drops a tag on the top-level map of a file, and when maps or keys are merged it keeps only the earlier file's tag.

**Reserved tag:** `!hide` is reserved for a future version of fyaml. Using it anywhere is an error.

**Core tags** are not custom tags. They are `!!str`, `!!int`, `!!float`, `!!bool`, `!!null`, `!!timestamp`, `!!binary`, `!!map`, `!!seq` and `!!merge`. In canonical mode and in JSON they are applied to the value and not written, except for `!!binary` in YAML. A core tag on the wrong kind of value, such as `!!str {a: 1}`, is ignored.

## Non-String Map Keys

YAML allows map keys to be non-string types (numbers, booleans, etc.). **fyaml preserves these key types for YAML output** but normalizes them to strings for JSON output (JSON format requirement).

- **YAML output** (both modes): Non-string keys are preserved. For example, `123: value` stays as `123: value`.
- **JSON output** (both modes): Non-string keys are converted to strings. For example, `123: value` becomes `"123": value`.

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
  "123": "numeric key",
  "true": "boolean key"
}
```

**Sort order:** Canonical mode sorts booleans and numbers first by value (`false` counts as 0 and `true` as 1), then null, then strings, then dates, then `!!binary` keys. In strings, digits sort by number, so `item2` comes before `item10`.

**Keys that become the same JSON string:** `1` and `"1"` are different keys in YAML but the same key in JSON. When a map has both, JSON output keeps the value of the one that comes last in the merged map, before sorting.

**Merged keys:** In canonical YAML and in JSON, keys that arrive through a merge (`<<: *base`) keep their type, just like keys written in the map itself. `0x10: a` merged into another map is the number `16` there too, not the string `"0x10"`.

A plain `<<` is a merge only as a map key. As a value it is the string `"<<"`.

## Empty Output

When no files are found:

- **YAML format**: Returns empty output (0 bytes) - aligns with `yq` behavior
- **JSON format**: Returns `null` - aligns with `jq` behavior

A warning is printed to stderr in both cases.

## Deterministic Output

Both modes are deterministic, making output suitable for version control and comparison. This means you can safely commit the generated output to version control and use the `--check` flag (see [Verify Output Matches Existing File](common-patterns.md#verify-output-matches-existing-file)) in CI to ensure the source files and generated output stay in sync.

## Converting YAML 1.1 Booleans

If your YAML files use `on`/`off` or `yes`/`no` for boolean values, fyaml will treat them as strings by default. This can cause issues if your tools expect actual boolean values.

**The Problem:**

If your source file contains:

```yaml
entity:
  id: example1
  attributes:
    enabled: on
    active: yes
```

The output will be:

```yaml
entity:
  attributes:
    active: "yes" # String, not boolean
    enabled: "on" # String, not boolean
  id: example1
```

This can cause validation errors or unexpected behavior in tools that expect boolean values.

**The Solution:**

Use the `--convert-booleans` flag to automatically convert these values:

```bash
fyaml --convert-booleans
```

Now the output will be:

```yaml
entity:
  attributes:
    active: true # Boolean, not string
    enabled: true # Boolean, not string
  id: example1
```

**What Gets Converted:**

The flag converts unquoted values to booleans:

| Input          | Output (with `--convert-booleans`) |
| -------------- | ---------------------------------- |
| `enabled: on`  | `enabled: true`                    |
| `enabled: off` | `enabled: false`                   |
| `enabled: yes` | `enabled: true`                    |
| `enabled: no`  | `enabled: false`                   |
| `enabled: y`   | `enabled: true`                    |
| `enabled: n`   | `enabled: false`                   |

**Important:** Quoted values are preserved as strings. If you want a value to remain a string, quote it:

| Input           | Output                   |
| --------------- | ------------------------ |
| `enabled: "on"` | `enabled: "on"` (string) |
| `name: on_call` | `name: on_call` (string) |

**Best Practice:**

For new files, use `true`/`false` directly in your source files. This avoids the need for the conversion flag:

```yaml
entity:
  id: example1
  attributes:
    enabled: true # Recommended: use true/false directly
    active: true
```

**Technical Note:** fyaml outputs YAML 1.2 format, which only recognizes `true`/`false` as booleans. Values like `on`/`off` and `yes`/`no` were valid booleans in YAML 1.1 but are treated as strings in YAML 1.2. The `--convert-booleans` flag converts these legacy values to their YAML 1.2 equivalents.
