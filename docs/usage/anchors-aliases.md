# YAML Anchors and Aliases

`--anchors` controls how far an anchor is shared. The default is `global`. Lookup is local-first: an alias uses the nearest level that defines the name.

```yaml
# shared/templates/common.yml
template: &common_template
  timeout: 30
  retries: 3
  enabled: true

# entities/item1.yml
entity:
  id: example1
  config: *common_template # Cross-file reference
  attributes:
    name: sample name
```

```bash
fyaml
```

## Scopes

- **`document`** — YAML's own rule. An anchor is visible only in the document that defines it. A later document in the same file cannot alias an earlier document's anchor. That alias fails with a located `unknown anchor` error that names the earlier definition and suggests `--anchors file`.
- **`file`** — Documents of the same file share anchors. Other files are not searched.
- **`folder`** — After the file's own documents, lookup searches the file's folder, then each parent folder up to the root, nearest first. A folder level is every anchor defined by any file directly in that folder, including regular files, `@` files, and anchors written on `!include` values. Sibling folders stay separate.
- **`global` (default)** — After the folder chain, lookup searches the rest of the tree.

## Lookup order

For each alias, fyaml searches outward and uses the first level that has the name:

1. The alias's own document. YAML's rule applies: the most recent preceding definition in that document.
2. Other documents of the same file, when the scope is `file`, `folder`, or `global`.
3. The file's folder, then each parent folder, nearest first, when the scope is `folder` or `global`.
4. Anywhere else in the tree, when the scope is `global`.

If that level has exactly one definition, the alias uses it. If it has two or more, packing fails with a located error that names the alias and every candidate. Defining the same name in several places is not an error by itself. A local alias still resolves in its own document even when many files reuse `&defaults`.

A tree that packs in v1 without shared anchors packs the same way under the new default, because those aliases already resolve inside their own documents.

`--enable-anchors` is a CLI-only alias: true is `--anchors global`, false is `--anchors document`. It is not deprecated. Setting it together with a conflicting `--anchors` is an error.

The config key is `anchors` and the environment variable is `FYAML_ANCHORS`. Precedence is flag, environment, config file, then the default.

## Preserve Mode vs Canonical Mode

The behavior differs between modes and output formats:

- **Canonical Mode** (`--mode canonical`): Aliases are **expanded** into their full content:
  ```yaml
  shared:
    templates:
      common:
        template:
          timeout: 30
          retries: 3
          enabled: true
  entities:
    item1:
      entity:
        id: example1
        config:
          enabled: true
          retries: 3
          timeout: 30
        attributes:
          name: sample name
  ```

- **Preserve Mode** (`--mode preserve`): In YAML output, both anchor definitions and alias references are preserved as written. This maintains the original YAML structure:
  ```yaml
  shared:
    templates:
      common:
        template: &common_template
          timeout: 30
          retries: 3
          enabled: true
  entities:
    item1:
      entity:
        id: example1
        config: *common_template # Alias reference preserved
        attributes:
          name: sample name
  ```

Local-first lookup can reuse a name in several files. Preserve YAML writes those `&name` definitions into one document. A YAML reader binds each alias to the nearest preceding definition in that document, which is not always the value packing chose. If the packed YAML would read back differently from the packed values, fyaml fails instead of writing it. Trees whose aliases only reuse a name inside their own document still preserve unchanged. Use `--mode canonical`, or give the reused names unique spellings. JSON always expands aliases, so this check does not apply.

## JSON Output Behavior

When using `--format json`, aliases are **always expanded** regardless of mode, because JSON doesn't support YAML anchors and aliases natively. Additionally, JSON output always sorts keys alphabetically, so key order is not preserved even in preserve mode:

```bash
# Both produce the same JSON output (aliases expanded)
fyaml --anchors global --mode preserve --format json
fyaml --anchors global --mode canonical --format json
```

**JSON output example:**

```json
{
  "entities": {
    "item1": {
      "entity": {
        "id": "example1",
        "config": {
          "enabled": true,
          "retries": 3,
          "timeout": 30
        },
        "attributes": {
          "name": "sample name"
        }
      }
    }
  },
  "shared": {
    "templates": {
      "common": {
        "template": {
          "timeout": 30,
          "retries": 3,
          "enabled": true
        }
      }
    }
  }
}
```

Note that:

- Anchor markers (`&anchor_name`) are removed
- Alias references (`*alias_name`) are expanded to their values
- Keys are sorted alphabetically (same in both preserve and canonical modes)

## Merge Keys (`<<:`)

Shared anchors work with merge keys in both modes. The merged content is applied correctly:

```yaml
# shared/defaults.yml
defaults: &common_defaults
  timeout: 30
  retries: 3
  enabled: true

# entities/item1.yml
entity:
  id: example1
  config:
    <<: *common_defaults # Merge from cross-file anchor
    name: Custom Config
    description: Override with custom values
```

## Important Notes

- **Default is global scope** — Lookup is local-first. An alias whose name is missing from every level in scope fails with a located `unknown anchor` error. Under `document`, `file`, or `folder`, the error names a definition the current scope cannot see and the `--anchors` value that would make it visible. An alias that no file defines keeps the ordinary unknown-anchor error.
- **Files must parse successfully** — If a file fails to parse (invalid YAML or syntax errors), its anchors won't be available to other files
- **Anchor resolution order** — Shared scopes collect anchors from all files first, then resolve each alias with the lookup order above. You can reference anchors defined in files that appear later in the directory structure.
- **Included files** — With file, folder, or global scope, an alias in a file loaded by `!include` resolves against the same anchors as packed files. Includes are on by default. That includes a fragment reached only through `!include` (for example under `--chroot`, outside the pack directory) and aliases inside nested includes. An anchor written on an `!include` value, such as `lint: &lint !include .x.yml`, is collected, so `*lint` in another file resolves to the included content when that definition is in scope. Without shared anchors, an alias whose anchor is not in that included file is an error
- **Leading document markers** — A comment, blank line, or `%YAML` directive before `---` is valid with file, folder, or global scope. Cross-file anchors are passed to the parser through a go-yaml alias-data plugin, and the file text is parsed as written
- **Preserve mode behavior (YAML only)** — In preserve mode with YAML output, alias references (`*alias`) are preserved in the output rather than expanded (this is intentional to preserve the original structure). In JSON output, aliases are always expanded regardless of mode

## Preserve Mode Validation

When using `--mode preserve` with `--anchors file`, `folder`, or `global` and `--format yaml`, fyaml validates that the output YAML is valid. If aliases appear before their anchor definitions in the output, fyaml will return an error with guidance on how to fix it.

**To ensure valid YAML in preserve mode:**

1. **Use `@` files for anchor definitions** — Files starting with `@` are processed first alphabetically, ensuring anchors appear before aliases:
   ```
   config/
     @anchors.yml          # Defines all anchors (processed first)
     entities/
       item1.yml           # Uses anchors
   ```

2. **Organize files alphabetically** — Name directories/files containing anchor definitions to sort before those using them:
   ```
   config/
     _shared/              # Underscore sorts before letters
       defaults.yml        # Anchor definitions
     entities/
       item1.yml           # Uses anchors
   ```

3. **Use canonical mode** — If file organization is difficult, use `--mode canonical` which expands aliases, avoiding ordering issues

**Example error when anchors appear after aliases:**

```bash
$ fyaml config/ --mode preserve --anchors global
Error: output YAML is invalid: unknown anchor "common_defaults": referenced
Enable --verbose flag to see the invalid YAML content
In preserve mode with --anchors file, folder, or global, anchor definitions must appear before their aliases.
Consider reorganizing files or using --mode canonical
```
