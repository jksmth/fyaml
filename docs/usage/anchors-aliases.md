# YAML Anchors and Aliases

`--anchors` controls how far an anchor is shared. The default is `document`: YAML's own rule, so an anchor is visible only inside its own `---` document. `--anchors folder` and `--anchors global` share anchors across files.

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
fyaml --anchors global
```

## Scopes

- **`document` (default)** — An anchor is visible only in the document that defines it. Nothing is shared across documents or files. A later document in the same file cannot alias an earlier document's anchor. That alias fails with a located `unknown anchor` error that names the earlier definition.
- **`folder`** — An anchor defined in an `@` file is visible in that folder and every folder below it. Anchors in root `@` files are visible everywhere. Unrelated folders can reuse a name. When two definitions are both in scope, the nearer one (the deepest folder) wins. Defining the same name twice in the same folder is an error that names both locations. A regular file's anchors stay visible only inside their own document, as in `document` mode.
- **`global`** — Every anchor is visible across the whole tree. Defining the same anchor name twice anywhere in the tree is an error that names both locations (`file:line:col`). Trees without clashes pack as they did with the old global table.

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

Folder scope can reuse a name in unrelated folders. Preserve YAML writes those `&name` definitions into one document. A YAML reader binds each alias to the nearest preceding definition in that document, which is not always the folder-scoped value. If the packed YAML would read back differently from the packed values, fyaml fails instead of writing it. Use `--mode canonical`, or give the reused names unique spellings. JSON always expands aliases, so this check does not apply.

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

- **Default is document scope** — An alias whose anchor is defined in another file fails with an error that names that file (relative to the pack directory) and the `--anchors` value that would make it visible. The alias's line and column stay in the message. An alias that no other file defines keeps the ordinary unknown-anchor error. Anchor names are looked up only after an unknown alias is seen
- **Files must parse successfully** — If a file fails to parse (invalid YAML or syntax errors), its anchors won't be available to other files
- **Anchor resolution order** — In folder and global scope, anchors are collected from all files first, then resolved. You can reference anchors defined in files that appear later in the directory structure. Within a file, an alias uses an anchor defined earlier in that document, then one from an earlier document when the scope shares documents, then the scoped definition
- **Included files** — With folder or global scope, an alias in a file loaded by `!include` resolves against the same anchors as packed files. Includes are on by default. That includes a fragment reached only through `!include` (for example under `--chroot`, outside the pack directory) and aliases inside nested includes. An anchor written on an `!include` value, such as `lint: &lint !include .x.yml`, is collected, so `*lint` in another file resolves to the included content when that definition is in scope. Without shared anchors, an alias whose anchor is not in that included file is an error
- **Leading document markers** — A comment, blank line, or `%YAML` directive before `---` is valid with folder or global scope. Cross-file anchors are passed to the parser through a go-yaml alias-data plugin, and the file text is parsed as written
- **Preserve mode behavior (YAML only)** — In preserve mode with YAML output, alias references (`*alias`) are preserved in the output rather than expanded (this is intentional to preserve the original structure). In JSON output, aliases are always expanded regardless of mode

## Preserve Mode Validation

When using `--mode preserve` with `--anchors folder` or `--anchors global` and `--format yaml`, fyaml validates that the output YAML is valid. If aliases appear before their anchor definitions in the output, fyaml will return an error with guidance on how to fix it.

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
In preserve mode with --anchors folder or --anchors global, anchor definitions must appear before their aliases.
Consider reorganizing files or using --mode canonical
```
