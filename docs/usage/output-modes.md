# Output Modes

fyaml supports two output modes that control how keys are ordered and whether comments are preserved:

## Canonical Mode (Default)

Canonical mode is the default and provides:

- **Sorted keys**: All map keys are sorted alphabetically
- **No comments**: Comments are removed from the output
- **Values as written**: Scalars keep the text and quotes they were written with, such as `0755`, `1.10` and `yes`. A YAML 1.1 boolean that fyaml read as a boolean is written as `true` or `false`. See [Values as written](output-format.md#values-as-written) and [YAML version](output-format.md#yaml-version)
- **Custom tags kept**: Tags such as `!Ref` and `!!set` stay in the output. See [Custom Tags](output-format.md#custom-tags)
- **YAML style**: Compact block sequences and single quotes for quotes fyaml adds, unless `--indent-lists` or `--quote` is set
- **Deterministic output**

This mode is ideal for:

- Tools that don't care about key ordering or comments
- When sorted keys make diffs more readable and predictable

Edit one small file, and the packed diff stays one line.

![fyaml diff](../demo/diff.gif)

```bash
fyaml --mode canonical    # Explicit canonical mode (default)
fyaml                     # Same as above
```

## Preserve Mode

Preserve mode maintains the authored structure where possible:

- **Authored key order**: Keys appear in the order they were written in source files
- **Comments preserved**: All YAML comments are maintained in the output
- **Deterministic output**: Same input always produces same output

**What Preserve Mode Guarantees:**

- Structure and comments are preserved where possible
- Deterministic output (same input = same output)
- Key ordering from source files is maintained
- Comments are preserved in YAML output
- A YAML 1.1 boolean that fyaml read as a boolean is written as `true` or `false`, because the packed file has no `%YAML` header. See [YAML version](output-format.md#yaml-version)
- Compact block sequences and the `--quote` style for quotes fyaml adds, unless `--indent-lists` or `--quote` is set. `--indent` also applies, as it does in canonical mode
- Keys fyaml creates from file or directory names are quoted when a plain scalar would be read as something other than a string, the same way canonical mode quotes them. Authored keys inside files stay as written
- Mapping keys are the same key when they have the same type and value, as in canonical mode. `1` and `"1"` stay separate, while `1` and `0x1` are one key. When two keys are the same, the later value wins and the earlier spelling stays
- When several files contribute `<<` to the same map, one `<<` list is written with the later file first, keeping each value as written
- Custom tags follow the same merge rules as canonical mode, including a tag on a file's top-level map and the later custom tag when maps or keys are merged. See [Custom Tags](output-format.md#custom-tags)

**What Preserve Mode Does NOT Guarantee:**

- Exact byte-for-byte preservation of YAML syntax
- Some YAML syntax may be normalized (e.g., merge keys `<<:` are printed without the explicit `!!merge` tag, even if present in source)
- If a later file would change an earlier explicit key only through `<<`, preserve mode fails and asks for canonical mode, because YAML lets the explicit key win

This mode is ideal for:

- Maintaining documentation in comments
- Preserving the authored key order from source files
- When you need deterministic output but can accept some YAML syntax normalization

```bash
fyaml --mode preserve     # Preserve order and comments
fyaml -m preserve         # Shorthand
```

## Mode Comparison Example

Given the same input files, here's how the output differs:

**Input (`entities/item1.yml`):**

```yaml
# This is a comment
zebra: value-z
alpha: value-a
```

**Canonical mode output:**

```yaml
alpha: value-a
zebra: value-z
```

**Preserve mode output:**

```yaml
# This is a comment
zebra: value-z
alpha: value-a
```

## JSON Output and Modes

When using JSON output format:

- **Key order**: JSON output sorts keys the same way canonical YAML does, regardless of mode
- **JSON keys**: By default each key is the source text of the scalar; `--normalize-values` writes the canonical YAML spelling
- **Comments**: JSON doesn't support comments, so comments are lost regardless of mode
- **Custom tags**: JSON doesn't support tags, so tags such as `!Ref` and `!!set` are dropped regardless of mode, with a warning for each
- Both modes produce deterministic JSON output

```bash
fyaml --format json --mode preserve    # Keys sorted like canonical YAML, comments lost
```
