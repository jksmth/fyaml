# Command Reference

Complete reference for all fyaml commands, flags, and options.

## Global Flags

These flags apply to all commands. Pack flags are registered only on `fyaml` and `fyaml pack`. Any boolean flag can be negated with `--no-`. `--x` together with `--no-x` is an error.

### `-v, --verbose`

Show debug output. All verbose output is written to stderr, so it doesn't interfere with piped stdout.

**Usage:**

```bash
fyaml -v pack config/
fyaml --verbose pack config/ -o output.yml
```

**Default:** `false` (disabled)

**Behavior:**

- When enabled, shows `[DEBUG] Processing: <filepath>` for each YAML/JSON file processed
- Warnings (e.g., empty directory) are always shown with `[WARN]` prefix, regardless of verbose flag
- All output goes to stderr, so stdout remains clean for piping
- Useful for debugging which files are being processed

**Output Example:**

```bash
$ fyaml -v pack config/
[DEBUG] Processing: /path/to/config/entities/item1.yml
[DEBUG] Processing: /path/to/config/entities/item2.yml
entities:
  item1:
    entity:
      id: example1
      attributes:
        name: sample name
  item2:
    entity:
      id: example2
      attributes:
        name: another name
```

## Commands

### `fyaml [DIR]`

Compile a directory of YAML/JSON files into a single document. This is the primary command.

**Synopsis:**

```bash
fyaml [global flags] [DIR] [flags]
```

**Arguments:**

- `DIR` - Directory to pack (default: current directory). Extra positional arguments are an error. `--dir` with a positional directory is also an error.

**Flags:**

- `-c, --check` - Compare generated output to `--output` file or stdin (if `--output` omitted or set to `-`), exit non-zero if different
- `--diff` - Print a unified diff on `--check` mismatch (default: false). `--diff=false` and `--no-diff` turn it off. The config key is `diff`. The environment variable is `FYAML_DIFF`.
- `--chroot string` - Security/confinement boundary for includes (default: same as DIR)
- `--yaml-version string` - YAML version used to read files: `auto`, `1.1`, or `1.2` (default: `auto`). `--convert-booleans` is an alias: true is `1.1`, false is `1.2`.
- `--dir string` - Explicitly specify directory to pack (avoids subcommand conflicts)
- `--anchors string` - How far anchors are shared: `document`, `file`, `folder` or `global` (default: `global`). `--enable-anchors` is an alias: true is `global`, false is `document`.
- `--includes` - Process file includes (`!include`, `!include-text`, `<<include()>>`) (default: true; `--includes=false` leaves them unresolved). `--enable-includes` is an alias.
- `--follow-external-symlinks` - Pack file symlinks that resolve outside the pack directory (default: false)
- `-f, --format string` - Output format: `yaml` or `json` (default: `yaml`)
- `--indent int` - Number of spaces for indentation. YAML 2-9 and JSON 1 or more (default: `2`). fyaml validates the YAML range itself.
- `--line-width int` - Wrap long plain YAML scalars at N columns. `0` (default) or a negative value disables wrapping. Ignored for JSON
- `--indent-lists` - Indent block sequences under their key (default: false). `--compact-sequences` is an alias: true keeps compact lists, false is `--indent-lists`.
- `--merge string` - Merge strategy: `shallow` (last wins) or `deep` (recursive) (default: `shallow`)
- `-m, --mode string` - Output mode: `canonical` (sorted keys, no comments) or `preserve` (authored order and comments) (default: `canonical`)
- `--normalize-values` - Write canonical YAML values in a standard form (`0755` as `493`, `1.10` as `1.1`) instead of as written (default: false). Cannot be used with `--mode preserve`. JSON values still convert to JSON types. JSON keys stay as written unless this flag is set, in which case they use the canonical YAML spelling.
- `-o, --output string` - Write output to file. `-` writes to stdout, or reads stdin when used with `--check` (default: stdout)
- `--quote string` - Style of quotes added to strings: `single`, `double`, or `legacy` (default: `single`). An empty value is rejected. Quotes already in the input stay as written unless `--normalize-values` is set.
- `-V, --version` - Print version information and exit

**Examples:**

```bash
# Pack current directory to stdout
fyaml

# Pack specific directory
fyaml config/

# Write to file
fyaml -o output.yml

# Output as JSON
fyaml config/ --format json -o output.json

# Preserve authored order and comments
fyaml config/ --mode preserve -o output.yml

# Verify output matches file
fyaml -o output.yml --check

# Verify output matches file and print a unified diff on mismatch
fyaml -o output.yml --check --diff

# Verify output matches stdin
fyaml --check < expected.yml

# Verify output matches stdin (explicit)
fyaml --check --output - < expected.yml

# Pack directory with conflicting name (e.g., directory named "pack")
fyaml --dir pack

# With verbose output
fyaml -v config/

# Show version
fyaml --version
```

**Exit Codes:**

- `0` - Success
- `1` - Pack or IO error
- `2` - `--check` mismatch (output differs from file)

### `fyaml pack [DIR]` (Alias)

An alias for `fyaml [DIR]` that works identically. Maintained for backward compatibility.

**Synopsis:**

```bash
fyaml [global flags] pack [DIR] [flags]
```

All flags and behavior are identical to the main `fyaml [DIR]` command.

**Examples:**

```bash
# These are equivalent:
fyaml config/
fyaml pack config/

# Both work with all flags:
fyaml config/ --format json
fyaml pack config/ --format json
```

### `fyaml unpack FILE DIR`

Split a YAML file into a folder tree that `pack` can render back.

**Synopsis:**

```bash
fyaml unpack FILE DIR [--split PATH]... [--dry-run] [--yaml-version auto|1.1|1.2]
```

**Arguments:**

- `FILE` - Input `.yml` or `.yaml` file
- `DIR` - New or empty destination directory

**Flags:**

- `--split string` - Split this dotted path one level. Repeatable. Each segment is an exact key or `*`. Quote a key that is empty or contains `.`, `[`, `]`, `*`, or a quote: `config["app.yaml"]`. Reported paths use the same form. With no `--split`, each top-level map is split one level.
- `--dry-run` - Print the planned tree and summary without writing. Runs the same destination checks as a write.
- `--yaml-version string` - YAML version used to read the input: `auto`, `1.1`, or `1.2` (default: `auto`). Same values as pack.

Unpack flags are registered only on `unpack`. Pack flags are not accepted.

**Behavior:**

- Best effort, always verified. Scalars, lists, anchored maps, unsafe names, and keys with comments stay in the parent `@` file.
- A comment on a key whose value would become a folder or file stays in the parent and is reported as `kept: has a comment that a file or folder can't hold`. Comments deeper inside the value survive, or the map stays whole if a file or folder would lose one.
- Reordering is allowed and reported. At every level, pack order is the order pack walks that folder, sorted by path. `@` sorts after digits and `-`, and before letters. A level is reported only when that order differs from the input.
- Before writing, unpack packs the planned tree and the input in preserve mode and in canonical mode, and compares both. Key order may differ only on the maps it reports. A mismatch writes nothing. Unpack writes lowercase `.yml` or `.yaml`, matching the input's family.
- `Kept` lists every key left in a parent `@` file, including nested levels that stayed unselected.
- An empty root map `{}` writes `@.yml` or `@.yaml`, matching the input, and reports that file name.
- Concurrent unpack runs on the same destination are unsupported.
- Unpack writes only to a new or empty destination folder. A destination that is not empty is `destination DIR is not empty: choose an empty or new folder`.
- Unpack refuses a destination that is a symlink. Each file is created exclusively, and a failed write removes only the files and folders that run created.
- List forms `groups[name]`, `rules[labels.severity]`, and `items[]` are parsed and rejected. List splitting will be added later.
- JSON input, multi-document input, duplicate keys, and an empty file are errors. An empty file reports `cannot unpack FILE: it is empty`.
- A `--split` pattern that matches nothing is an error, and the message names the pattern.
- A top-level list or scalar is an error, and unpack writes nothing: `cannot unpack FILE: the top level is a list, and fyaml folders need a map at the top` (or `a scalar`).
- `--split 'services.*.environment'` splits one level inside each service environment.
- `Kept` lists every entry left in a parent `@` file. The summary prints `kept PATH: reason` for a surprising stay. Expected stays such as a scalar, a list, an alias, an unselected key, a map with no map children, or a map whose children could not be split stay in `Kept` and in `--verbose` debug output.
- A key kept because its quoting, tag, or a file-name quote would change it is reported as `kept PATH: its quoting can't be kept in a file name`, `kept PATH: its tag can't be kept in a file name`, or `kept PATH: a file name would quote this key`.
- An empty map, a flow-style map, or a map whose explicit tag a file or folder can't hold stays in the parent and is reported as `kept PATH: empty map`, `kept PATH: flow style can't be kept in a file`, `kept PATH: flow style can't be kept in a folder`, `kept PATH: a !!map tag can't be kept in a file`, or `kept PATH: its tag can't be kept in a folder`.
- `!include` is never reconstructed.

See [Unpack a YAML File](usage/unpack.md).

**Examples:**

```bash
fyaml unpack ci.yml ci/ --split jobs
fyaml unpack values.yml values/ --dry-run
```

### `fyaml version`

Print version information. Both `fyaml version` (subcommand) and `fyaml --version` or `fyaml -V` (flag) work identically.

**Synopsis:**

```bash
fyaml version
# or
fyaml --version
```

**Output:**

```
1.0.3 (commit: c56e30ab7375f56ea0a57944b1354b970e66d7b2, date: 2025-12-29T23:31:56Z)
```

**Exit Codes:**

- `0` - Success

## Symlinks

fyaml walks the pack directory without following directory symlinks. A symlink to a directory is skipped, including one whose name ends in `.yml`, `.yaml`, or `.json`.

File symlinks use the link's own name for the same filters as regular files. A link named `notes.txt` or `.secret.yml` is skipped. A link named `alias.yml` is packed under the key `alias`. The target's file name is not used as the key.

The target is packed when the fully resolved path (symlink chains included) stays inside the pack directory. The pack directory is resolved the same way, so a pack path that runs through a symlinked parent, such as macOS `/tmp` pointing at `/private/tmp`, still counts as inside.

A file symlink that resolves outside the pack directory fails the pack:

```text
symlink leak.yml points outside the pack directory (/tmp/fyaml-secret.yml); use --follow-external-symlinks to allow
```

`--follow-external-symlinks` packs those outside targets. The flag applies to files in the tree. `!include`, `!include-text`, and `<<include()>>` keep their own path checks.

A dangling file symlink fails the pack and names the link:

```text
symlink gone.yml is broken: target /path/to/missing.yml does not exist
```

Sockets, FIFOs, and device files are skipped and are not opened. The same applies when a file symlink's final target is one of those.

## Flags Reference

### `-c, --check`

Compare the generated output with an existing file specified by `--output`. Exits with code 2 if they differ.

**Usage:**

```bash
fyaml -o output.yml --check
```

**Behavior:**

- Requires `--output` to be specified
- Reads the existing file (if it exists)
- Pack writes LF line endings
- Compares byte-by-byte with generated output
- Prints `fyaml check: output is not up to date` to stderr if different (no output if same)
- `--diff` also prints a unified diff to stderr on a mismatch
- Exits with code 2 if different, exits with code 0 if same
- Useful in CI/CD to verify configuration hasn't changed

**Exit Codes:**

- `0` - Output matches the file
- `2` - Output differs from the file
- `1` - Error (file read error, etc.)

**Examples:**

```bash
# Verify in CI
fyaml -o config.yml --check

# Print a unified diff when the file is out of date
fyaml -o config.yml --check --diff

# Check exit code to distinguish between errors and mismatches
fyaml -o config.yml --check
exit_code=$?
if [ $exit_code -eq 2 ]; then
    echo "Configuration is out of date!"
    exit 1
elif [ $exit_code -ne 0 ]; then
    echo "Error occurred during packing"
    exit $exit_code
fi
```

### `--diff`

Print a unified diff to stderr when `--check` finds a mismatch. Off by default. `--check` still prints `fyaml check: output is not up to date` first, then the diff.

**Usage:**

```bash
fyaml -o output.yml --check --diff
```

**Default:** `false`

`--diff=false` and `--no-diff` turn the flag off. The config key is `diff`. The environment variable is `FYAML_DIFF`. Precedence is flag, environment, config file, then the default.

The diff is from the expected content to the packed output. Pack writes LF line endings.

### `--yaml-version`

Choose how files are read: `auto`, `1.1`, or `1.2`.

**Usage:**

```bash
fyaml --yaml-version auto
```

**Default:** `auto`

**Behavior:**

- `auto` applies YAML 1.1 booleans only to a document that declares `%YAML 1.1`. Every other document is YAML 1.2.
- `1.1` reads every document as YAML 1.1, including mapping keys. A mapping key read as a YAML 1.1 boolean, such as `on` in a GitHub Actions workflow, logs a warning with the file and line.
- `1.2` ignores `%YAML` headers and reads every document as YAML 1.2.
- Quoted values stay strings.
- Packed YAML writes a boolean that was read as YAML 1.1 as `true` or `false`, because the output has no `%YAML` header.
- `--convert-booleans` is an alias: true is `1.1`, false is `1.2`. Setting both flags to different values is an error.

**See also:** [Usage Guide - YAML version](usage/output-format.md#yaml-version).

### `--dir`

Explicitly specify the directory to pack. This is useful when a directory has the same name as a subcommand (e.g., `pack` or `version`). A positional directory together with `--dir` is an error.

**Usage:**

```bash
fyaml --dir config/
fyaml --dir pack
```

**Behavior:**

- Takes precedence over a missing positional argument
- If both `--dir` and a positional argument are provided, the extra argument is an error
- Useful for packing directories named `pack` or `version` without ambiguity

**Examples:**

```bash
# Pack directory named "pack" (avoids subcommand conflict)
fyaml --dir pack

# Pack directory named "version"
fyaml --dir version

# --dir with a positional argument is an error
fyaml --dir config/ other/
```

**See also:** [Usage Guide - Subcommand and Directory Name Conflicts](usage/troubleshooting.md#subcommand-and-directory-name-conflicts) for more details.

### `--anchors`

How far YAML anchors are shared: `document`, `file`, `folder`, or `global`.

**Usage:**

```bash
fyaml config/ --anchors global
fyaml config/ --anchors folder --mode preserve
fyaml config/ --anchors global -o output.yml
```

**Default:** `global`

**Values:**

- `document` — YAML's own rule. An anchor is visible only inside its own `---` document.
- `file` — Documents of the same file share anchors.
- `folder` — After the file, lookup searches that folder and each parent folder, nearest first. Any file directly in the folder can define the anchor.
- `global` — After the folder chain, lookup searches the rest of the tree. This is the default.

Lookup uses the first level that has the name. One definition at that level is used. Two or more are an error that names the alias and every candidate. Reusing a name in several places is not an error unless an alias can see more than one definition at the nearest level.

`--enable-anchors` is a CLI-only alias, visible in help and not deprecated: true is `global`, false is `document`. It accepts `--enable-anchors`, `--enable-anchors=false`, and `--no-enable-anchors`. Setting it together with a conflicting `--anchors` is an error.

The config key is `anchors`. The environment variable is `FYAML_ANCHORS`. Precedence is flag, environment, config file, then the default. An unknown value is rejected and the error quotes it.

**Behavior:**

- File, folder, and global scope collect anchors from the tree and resolve aliases during parsing
- Aliases inside `!include` files use the same scoped table, including nested includes and files outside the pack directory that are loaded only because of the include. An anchor written on an `!include` value is collected. Includes are on by default.
- Supplies collected anchors to the parser through a go-yaml alias-data plugin. A comment, blank line, or `%YAML` directive before `---` keeps its place in the file, so document numbering and error line numbers stay aligned with the source
- Works with both alias references (`*alias`) and merge keys (`<<: *alias`)
- Files that fail to parse won't contribute anchors to other files

**When the scope is `document`:**

An alias resolves only against anchors earlier in the same document. If the name is missing there and another document or file defines it, packing fails. The error names the alias, the file that uses it, the definition (relative to the pack directory), and `--anchors file`, `--anchors folder`, or `--anchors global` as appropriate. The alias's line and column stay in the message. When no other file defines the name, the error stays the ordinary unknown-anchor message.

**Mode Differences:**

- **Canonical mode**: Aliases are expanded into their full content
- **Preserve mode**: Alias references are preserved as `*alias_name` to maintain the original structure

**Example:**

Using `@` files to ensure anchors appear before aliases:

```yaml
# @anchors.yml (processed first alphabetically)
common_template: &common_template
  timeout: 30
  retries: 3
  enabled: true

# entities/item1.yml
entity:
  id: example1
  config: *common_template
  attributes:
    name: sample name
```

**Output (canonical mode):**

```yaml
common_template:
  enabled: true
  retries: 3
  timeout: 30
entities:
  item1:
    entity:
      attributes:
        name: sample name
      config:
        enabled: true
        retries: 3
        timeout: 30
      id: example1
```

**Output (preserve mode):**

```yaml
common_template: &common_template
  timeout: 30
  retries: 3
  enabled: true
entities:
  item1:
    entity:
      id: example1
      config: *common_template
      attributes:
        name: sample name
```

**Preserve Mode Validation:**

When using `--mode preserve` with `--anchors file`, `folder`, or `global` and `--format yaml`, fyaml validates that the output YAML is valid. If the output contains aliases that appear before their anchor definitions, fyaml will return an error. Use the `--verbose` flag to see the invalid YAML content in the error output. If folder-scoped reuse of a name would write YAML that reads back differently, packing fails and asks for canonical mode or unique anchor names.

**To ensure valid YAML in preserve mode:**

- Use `@` files for anchor definitions (processed first alphabetically)
- Organize files so anchor definitions come before files that use them
- Use `--mode canonical` to expand aliases and avoid ordering issues

**Limitations:**

- Files that fail to parse (due to invalid YAML or unresolvable aliases) won't have their anchors available to other files
- Circular anchor dependencies are supported but may require multiple processing passes
- The common pattern (anchors in shared/definition files, aliases in entity/config files) works well, but in preserve mode you may need to reorganize files or use `@` files to ensure valid YAML
- Sharing across documents of one file requires `--anchors file`, `folder`, or `global`. Sharing across files requires `folder` or `global`. The default is `global`.
- In preserve mode with YAML output, invalid YAML (aliases before anchors) will cause an error

**See also:** [YAML Anchors and Aliases](usage/anchors-aliases.md) in the Usage Guide for detailed information.

### `--includes`

Control processing of file includes. This is an extension to the FYAML specification. Includes are on by default. This default is a v2 breaking change from v1, where includes required `--enable-includes`. `--enable-includes` remains a CLI-only alias for `--includes`.

**Usage:**

```bash
fyaml config/
fyaml config/ --includes=false
```

**Default:** `true` (enabled). Pass `--includes=false` to leave `!include`, `!include-text`, and `<<include()>>` unresolved.

**Include Mechanisms:**

When includes are enabled (the default), fyaml processes three include mechanisms:

| Syntax          | Purpose                                    | Example                            |
| --------------- | ------------------------------------------ | ---------------------------------- |
| `!include`      | Include parsed YAML structures             | `config: !include defaults.yml`    |
| `!include-text` | Include raw text content                   | `command: !include-text script.sh` |
| `<<include()>>` | Alias for `!include-text` (CircleCI style) | `command: <<include(script.sh)>>`  |

**Processing Order:**

1. `!include` tags are processed first (YAML structures merged)
2. `!include-text` tags are processed (text content replaced)
3. `<<include()>>` directives are processed (backward compatibility)

**Behavior:**

- **Chroot boundary**: All includes must resolve to paths within the chroot boundary (defaults to pack directory)
- **Chroot-root paths**: A path with a leading `/` resolves from the chroot root. `--chroot` defaults to DIR, so the plain case roots at DIR
- **Relative paths**: Any other path is resolved relative to the file containing the include
  - For nested includes, those paths in included files are resolved relative to the included file's location, not the original file
- **Absolute filesystem paths**: Not supported. A leading `/` always means the chroot root
- **Nested includes**:
  - `!include` supports nested includes — included YAML files can contain their own `!include`, `!include-text`, or `<<include()>>` directives
  - `!include-text` and `<<include()>>` are single-level only — the included text content is not processed for further includes
- **JSON file support**:
  - `<<include()>>` works in JSON files (standard JSON)
  - `!include` and `!include-text` tags work in JSON files (non-standard JSON, but supported by fyaml)
  - YAML files can include JSON files using `!include`
- **`<<include()>>` replacement**: Each `<<include(path)>>` in a scalar is replaced with that file's contents. Surrounding text stays, and one value may hold several directives. Replacement uses the matches in the original scalar, so included text is copied through unchanged. A missing file is an error. The same replacement applies to a JSON string.

**Examples:**

```bash
# Process includes (default)
fyaml config/

# Leave includes unresolved
fyaml config/ --includes=false

# Combine with other flags
fyaml config/ -o output.yml
fyaml config/ --format json
```

**Example: Including YAML Structures**

```yaml
# entities/item1.yml
entity:
  id: example1
  config: !include ../shared/defaults.yml
  attributes:
    name: sample name
```

**Example: Including Text Content**

```yaml
# entities/item1.yml
entity:
  id: example1
  attributes:
    name: sample name
  steps:
    - run:
        command: !include-text scripts/hello.sh
```

**Example: CircleCI Style**

```yaml
# When the scalar is only the directive, this matches !include-text.
command: <<include(scripts/hello.sh)>>

# Each directive in a larger value is replaced in place.
# One value may hold several.
run: echo <<include(scripts/hello.sh)>> && echo <<include(scripts/bye.sh)>>
```

**Error Cases:**

- `!include` on non-scalar — "must be used on a scalar value"
- Missing file — `cannot include "path/to/file" at file.yml:1:4: file not found`
- Path escapes chroot boundary — `cannot include "../outside.yml" at file.yml:1:4: path is outside the chroot <chroot>`
- Invalid YAML/JSON in included file — "failed to parse YAML/JSON in path"
- Cyclic `!include` — include cycles are detected and reported as an error

**Note:** With `--includes=false`, `!include`, `!include-text`, and any scalar that contains a `<<include(file)>>` directive stay in the packed document, and the command exits 0. fyaml writes a warning to stderr for each of those, naming the file and location and stating that `--includes` is required to process it. One warning is written per scalar, including when the directive is only part of the value. JSON output also warns that it dropped each `!include` and `!include-text` tag.

**See also:** [Usage Guide - File Includes](usage/file-includes.md) for complete usage documentation and examples.

### `--follow-external-symlinks`

Pack file symlinks whose targets resolve outside the pack directory.

**Usage:**

```bash
fyaml config/ --follow-external-symlinks
```

**Default:** `false`

Without the flag, a file symlink is packed only when its fully resolved target stays inside the pack directory. An outside target fails the pack and names the link, the target, and this flag. A dangling link always fails and names the link. Directory symlinks are never followed. Sockets, FIFOs, and device files are skipped.

The flag applies to files walked in the pack tree. It does not change `!include`, `!include-text`, or `<<include()>>`.

**See also:** [Symlinks](#symlinks) and [File Naming - Symlinks](usage/file-naming.md#symlinks).

### `--chroot`

Set the security/confinement boundary for includes. This allows includes from outside the pack directory but within the specified chroot boundary.

**Usage:**

```bash
fyaml config1 --chroot .
fyaml config1 --chroot /path/to/project-root
```

**Default:** Same as DIR (pack directory)

**Behavior:**

- If not set: Includes must be within the pack directory (DIR) - default behavior
- If set: Includes can come from outside DIR but must be within the chroot boundary
- Does NOT affect what gets packed - DIR still controls which files appear in output
- A path with a leading `/` in `!include`, `!include-text`, or `<<include()>>` resolves from the chroot root
- Any other path remains relative to the file containing the include

**Use Case: Shared Includes**

The primary use case for `--chroot` is sharing include files across multiple configuration directories:

```
project-root/
  shared-includes/
    common.yaml
  config1/
    app.yaml  # !include ../shared-includes/common.yaml
  config2/
    app.yaml  # !include ../shared-includes/common.yaml
```

```bash
# From project-root/
fyaml config1 --chroot .
fyaml config2 --chroot .
```

Both configs can reference the same `shared-includes/` directory.

**Security:**

- The chroot boundary is a security/confinement boundary (like Unix `chroot`)
- It prevents includes from accessing files outside the specified boundary
- Only affects where includes can come from, not what gets packed

**Examples:**

```bash
# Default behavior (chroot = DIR)
fyaml config/

# Allow includes from project root
fyaml config/ --chroot .

# Allow includes from specific directory
fyaml config/ --chroot /path/to/project
```

### `-f, --format`

Specify the output format. Valid values: `yaml` or `json`.

**Usage:**

```bash
fyaml config/ --format json
fyaml config/ -f yaml
```

**Default:** `yaml`

**Behavior:**

- `yaml` - Outputs YAML format (default)
- `json` - Outputs JSON format with 2-space indentation
- `!!binary` values are JSON strings of the original base64 text (whitespace removed). See [Binary Data](usage/output-format.md#binary-data)
- Custom tags such as `!Ref` and `!!set` are kept in YAML. JSON drops them, keeps the values, and prints a warning for each. See [Custom Tags](usage/output-format.md#custom-tags)
- Empty output behavior differs by format (see below)

**Examples:**

```bash
# YAML output (default)
fyaml

# JSON output
fyaml --format json

# JSON to file
fyaml -f json -o config.json

# Pack specific directory as JSON
fyaml config/ --format json
```

**Empty Output:**

- YAML format: Returns empty output (0 bytes) when no files found
- JSON format: Returns `null` when no files found

**See also:** [Usage Guide - Output Format](usage/output-format.md) for more details on YAML and JSON output behavior.

### `--indent`

Specify the number of spaces used for indentation in both YAML and JSON output.

**Usage:**

```bash
fyaml config/ --indent 2
fyaml config/ --indent 4
```

**Default:** `2`

**Behavior:**

- Applies to both YAML and JSON output formats
- **YAML:** fyaml rejects values outside 2-9, including 1 and 10
- **JSON:** any integer of 1 or more is accepted
- `--indent 0` is rejected on the command line. In the library, `Indent: 0` means the default of 2
- YAML output uses the specified indent spacing (when within 2-9)
- JSON output uses the specified indent spacing

**Examples:**

```bash
# Default 2-space indent (YAML)
fyaml

# 4-space indent (YAML)
fyaml --indent 4

# 2-space indent (JSON)
fyaml --format json --indent 2

# 4-space indent (JSON)
fyaml --format json --indent 4
```

**Note:** The default indent of 2 spaces is the widely accepted convention for YAML and JSON. You can override this if your project uses a different indentation style.

**See also:** [Usage Guide - Output Format](usage/output-format.md) for more details on YAML and JSON formatting.

### `--indent-lists`

Indent block sequences under their key. The default writes compact sequences, aligned with the key.

**Usage:**

```bash
fyaml --indent-lists
fyaml --no-indent-lists
```

**Default:** `false`

**Behavior:**

- Applies to YAML output in both canonical and preserve mode
- Default compact style:

```yaml
items:
- name: first
```

- `--indent-lists` restores indented sequences:

```yaml
items:
  - name: first
```

- `--compact-sequences` is an alias with inverted values: `--compact-sequences` or `--compact-sequences=true` keeps the default, and `--compact-sequences=false` is `--indent-lists`. The alias is not deprecated
- Setting `--indent-lists` and `--compact-sequences` to values that disagree is an error
- JSON output ignores this flag

**See also:** [Usage Guide - Output Format](usage/output-format.md)

### `--compact-sequences`

Alias for `--indent-lists`. True keeps compact block sequences. False indents them.

**Usage:**

```bash
fyaml --compact-sequences
fyaml --compact-sequences=false
```

**Default:** `true`

**Behavior:**

- `--compact-sequences=false` is the same as `--indent-lists`
- `--compact-sequences` or `--compact-sequences=true` is the same as the default
- Setting this alias and `--indent-lists` to values that disagree is an error
- The alias stays visible in help and is not deprecated
- JSON output ignores this flag

**See also:** [`--indent-lists`](#--indent-lists)

### `--line-width`

Wrap long plain scalars in YAML output.

**Usage:**

```bash
fyaml --line-width 80
fyaml --line-width 0
```

**Default:** `0` (no wrapping)

The same default is `PackOptions.LineWidth` in the Go API. `0` is the zero value, so existing callers keep unwrapped output.

**Behavior:**

- Applies to YAML output only
- `N > 0` wraps long plain scalars at N columns via go-yaml `WithLineWidth(N)`. A single word longer than N stays intact. go-yaml replaces a positive width that is at most twice the indent with 80 columns
- `0` and any negative value do not wrap. Output matches the default (no flag)
- JSON output is unchanged when this flag is set. JSON is produced by `encoding/json`, which does not wrap strings. The flag is accepted and ignored, the same way `--quote` and `--indent-lists` apply only to YAML. `--indent` still applies to both formats

**Examples:**

```bash
# Default: long plain scalars stay on one line
fyaml

# Wrap at 80 columns
fyaml --line-width 80

# Explicitly disable wrapping (same as the default)
fyaml --line-width 0
fyaml --line-width -1

# JSON ignores line width
fyaml --format json --line-width 40
```

**See also:** [Usage Guide - Output Format](usage/output-format.md) and [API Reference](api.md).

### `--merge`

Control how maps are merged when multiple files contribute to the same key.

**Usage:**

```bash
fyaml --merge shallow    # Default: later files completely replace earlier ones
fyaml --merge deep       # Recursively merge nested maps
```

**Default:** `shallow`

**Valid Values:**

- `shallow`: Later file's value completely replaces earlier one (default, backward compatible)
- `deep`: Nested maps are merged recursively, only replacing values at the leaf level

**When to use:**

- **Shallow merge** (default): Use when you want later files to completely override earlier ones. This is the default behavior and maintains backward compatibility.
- **Deep merge**: Use when you want to combine configuration from multiple files, preserving values from earlier files that aren't overridden.

**Behavior:**

- **Shallow merge**: If two files define the same key, the entire value from the later file replaces the earlier one, even for nested maps.
- **Deep merge**: If both sides are maps, they are merged recursively. Non-map values or type mismatches use shallow behavior (replace).

**Important Notes:**

- Arrays always use "replace" behavior (last wins) even in deep merge mode
- Deep merge only affects nested maps - scalar values and arrays are always replaced
- Applies to all merging scenarios: root-level files, `@` files, and `@` directories

**Examples:**

```bash
# Use shallow merge (default)
fyaml config/

# Use deep merge to combine nested configurations
fyaml config/ --merge deep

# Combine with other flags
fyaml config/ --merge deep --mode preserve
fyaml config/ --merge deep --format json
```

**Example transformation:**

Input files:

**`@base.yml`:**

```yaml
config:
  setting1: value1
  nested:
    a: 1
    b: 2
```

**`@override.yml`:**

```yaml
config:
  setting2: value2
  nested:
    c: 3
```

Output with `--merge shallow` (default):

```yaml
config:
  setting2: value2
  nested:
    c: 3
```

Output with `--merge deep`:

```yaml
config:
  setting1: value1
  setting2: value2
  nested:
    a: 1
    b: 2
    c: 3
```

**See also:** [Usage Guide - Merge Behavior](usage/directory-structure.md#merge-behavior) for more details and examples.

### `-m, --mode`

Select the output mode that controls key ordering and comment preservation.

**Usage:**

```bash
fyaml --mode canonical    # Default: sorted keys, no comments
fyaml -m preserve         # Preserve order and comments
```

**Default:** `canonical`

**Valid Values:**

- `canonical` (default) - Keys are sorted alphabetically, comments are removed
- `preserve` - Maintains authored key order and preserves comments

**Behavior:**

**Canonical Mode (Default):**

- All map keys are sorted alphabetically
- Comments are removed from output
- Custom tags such as `!Ref` and `!!set` are kept
- Scalar values keep the text and quotes they were written with, unless `--normalize-values` is set
- Deterministic output
- Ideal for tools that don't care about key ordering or comments, and when sorted keys make diffs more readable

**Preserve Mode:**

- Keys maintain the order they appear in source files
- Comments are preserved in YAML output
- Deterministic output (same input always produces same output)
- YAML syntax may be normalized (e.g., merge keys `<<:` are printed without the explicit `!!merge` tag)
- Keys created from file or directory names are quoted when a plain scalar would be read as something other than a string. Authored keys inside files stay as written
- Ideal for maintaining documentation in comments and preserving the authored structure from source files

**Interaction with JSON Output:**

- **Key order**: JSON output sorts keys the same way canonical YAML does, regardless of mode
- **Comments**: JSON doesn't support comments, so comments are lost regardless of mode
- **Custom tags**: JSON doesn't support tags, so they are dropped regardless of mode, with a warning for each
- Both modes produce deterministic JSON output

**Examples:**

```bash
# Canonical mode (default)
fyaml
fyaml --mode canonical

# Preserve mode
fyaml --mode preserve
fyaml -m preserve

# Preserve mode with JSON output (keys sorted alphabetically, comments lost)
fyaml --mode preserve --format json -o output.json

# Combine with other flags
fyaml config/ --mode preserve -o output.yml
fyaml -m preserve --yaml-version 1.1
```

**When to Use Each Mode:**

- **Use canonical mode when:**
  - You need sorted keys (makes diffs more readable)
  - The target tool doesn't care about key ordering or comments
  - You prefer a consistent, predictable key order

- **Use preserve mode when:**
  - You want to maintain documentation in comments
  - You want to preserve the authored key order from source files
  - The target tool or your workflow benefits from maintaining source structure

**Note:** Both modes are deterministic and suitable for version control and CI/CD. The difference is in key ordering (sorted vs. authored) and comment preservation.

**See also:** [Usage Guide - Output Modes](usage/output-modes.md) for detailed documentation and examples.

### `--normalize-values`

Rewrite canonical YAML scalars from their resolved value, for example `0755` as `493` and `1.10` as `1.1`. A float keeps a float spelling, so `1.0` stays `1.0`. The default keeps values as written.

**Usage:**

```bash
fyaml --normalize-values
```

**Default:** `false`

**Behavior:**

- Canonical YAML writes `0755`, `1.10`, dates, `~`, `yes` and quoted strings as they appear in the source
- `--normalize-values` restores the rewritten spelling used by earlier versions
- `--normalize-values` with `--mode preserve` is an error
- JSON values always convert to JSON types. JSON keys stay as written unless this flag is set, in which case they use the canonical YAML spelling
- `--quote` styles quotes that fyaml adds. Quotes already in the input stay as written unless `--normalize-values` is set

**See also:** [Usage Guide - Values as written](usage/output-format.md#values-as-written)

### `--quote`

Choose the quotes fyaml adds to strings in YAML output.

**Usage:**

```bash
fyaml --quote single
fyaml --quote double
fyaml --quote legacy
```

**Default:** `single`

**Behavior:**

- `single` prefers single quotes. `double` prefers double quotes. `legacy` uses mixed quoting
- Quotes already in the input stay as written unless `--normalize-values` is set
- By default, `--quote` mainly affects keys fyaml creates from file names, such as `no.yml`, and quotes written for an empty included string
- With `--normalize-values`, `--quote` also styles the quotes written for normalized strings
- An empty or unknown value is rejected
- Applies to YAML output in both canonical and preserve mode, for quotes fyaml adds
- JSON output ignores this flag

**See also:** [Usage Guide - Values as written](usage/output-format.md#values-as-written)

### `-o, --output`

Specify the output file path. If not provided, output is written to stdout.

**Usage:**

```bash
fyaml -o output.yml
fyaml --output /path/to/output.yml
```

**Behavior:**

- File is written atomically (creates temp file, then renames)
- File permissions are set to `0644`
- If the file exists, it's overwritten
- Parent directories are not created automatically (must exist)
- `-` writes to stdout when `--check` is not set. With `--check`, `-` reads the expected content from stdin

**Examples:**

```bash
# Write to current directory
fyaml -o config.yml

# Write to specific path
fyaml -o /tmp/output.yml

# Write to subdirectory (must exist)
fyaml -o build/config.yml

# Pack specific directory to file
fyaml config/ -o output.yml
```

## Exit Codes

fyaml uses the following exit codes:

| Code | Meaning  | When It Occurs                                       |
| ---- | -------- | ---------------------------------------------------- |
| `0`  | Success  | Packing succeeded, or `--check` found no differences |
| `1`  | Error    | Pack error, IO error, invalid format, etc.           |
| `2`  | Mismatch | `--check` found differences between output and file  |

**Examples:**

```bash
# Success
fyaml  # exits 0

# Error - invalid directory
fyaml /nonexistent  # exits 1

# Mismatch - config out of date
fyaml -o config.yml --check  # exits 2 if different
```

## Default Behavior

### Default Directory

If no directory is specified, fyaml packs the current working directory:

```bash
# These are equivalent
fyaml
fyaml .
```

### Default Output

If no output file is specified, output goes to stdout:

```bash
# Output to stdout
fyaml

# Output to file
fyaml -o output.yml

# Pack specific directory to stdout
fyaml config/
```

### Default Format

Default output format is YAML:

```bash
# YAML output (default)
fyaml

# JSON output
fyaml --format json

# Pack specific directory as JSON
fyaml config/ --format json
```

## YAML version directives

A `%YAML 1.x` directive is accepted and does not appear in the packed output. With `-v`, a debug line names the file and the version. `--yaml-version auto` applies YAML 1.1 booleans to a document that declares `%YAML 1.1`. See [`--yaml-version`](#--yaml-version).

## Error Messages

### Common Errors

**"pack error: failed to build filetree: ..."**

- Directory doesn't exist
- Permission denied
- Invalid path
- Error message includes the underlying error details

**"pack error: failed to marshal tree: ..."**

- Invalid YAML/JSON in files
- File contains non-map top-level value
- Error message includes the underlying error details (often includes file path and line/column information)

**"expected a map, got a `<type>` which is not supported at this time for \"<filepath>\"**

- File has top-level scalar or array instead of map
- `<type>` is the Go type (e.g., `string`, `[]interface{}`)
- `<filepath>` is the full path to the problematic file
- See [Usage Guide - File Content Requirements](usage/limitations.md#file-content-requirements) for details

**"invalid format: <format> (must be 'yaml' or 'json')"**

- Invalid `--format` value
- Use `yaml` or `json` only

**"invalid quote: <value> (must be 'single', 'double', or 'legacy')"**

- Invalid or empty `--quote` value
- Use `single`, `double`, or `legacy`

**"--indent-lists and --compact-sequences are set to different values"**

- `--indent-lists` and its `--compact-sequences` alias disagree
- Use one flag, or set them to matching values (`--indent-lists` with `--compact-sequences=false`)

**"invalid indent: <n> (must be 2-9 for YAML)"**

- YAML `--indent` is outside 2-9
- JSON `--indent` must be 1 or more

**"--check requires --output to be specified"**

- `--check` flag used without `--output`
- Must specify output file when using `--check`

**"failed to read output file: ..."**

- Error reading file for `--check` comparison
- File may be unreadable (permission issue)

**"warning: no YAML/JSON files found in directory: <path>"**

- Directory contains no `.yml`, `.yaml`, or `.json` files
- Not an error, but output will be empty/null

## Performance Considerations

- Files are processed in memory
- Suitable for typical configuration files (KB to low MB)
- Very large files (hundreds of MB) may consume significant memory
- Processing is single-threaded

## Troubleshooting

### Subcommand and Directory Name Conflicts

If you have a directory named `pack`, `unpack`, or `version`, use the `--dir` flag to explicitly specify the directory:

```bash
# Pack directory named "pack"
fyaml --dir pack

# Pack directory named "version"
fyaml --dir version
```

Use `--dir` to pack that directory. A positional argument together with `--dir` is an error. See [Usage Guide - Subcommand and Directory Name Conflicts](usage/troubleshooting.md#subcommand-and-directory-name-conflicts) for more details.

## See Also

- [Usage Guide](usage/index.md) - Common usage patterns and limitations
- [Examples](examples.md) - Detailed examples
