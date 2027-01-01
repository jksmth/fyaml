# YAML Version Example

This example shows `--yaml-version`. The default `auto` reads YAML 1.1 booleans only in a file that declares `%YAML 1.1`. `--yaml-version 1.1` reads every file as YAML 1.1. `--convert-booleans` is an alias for that setting.

## Structure

```
with-booleans/
  config/
    settings.yml
    legacy.yml
```

## Usage

### Default (`auto`)

```bash
fyaml examples/with-booleans
```

`settings.yml` has no `%YAML 1.1` header, so `on`/`off` and `yes`/`no` stay strings. `legacy.yml` declares `%YAML 1.1`, so those words become booleans and the packed file writes `true`/`false`:

```yaml
config:
  legacy:
    debug: false
    enabled: true
  settings:
    debug: off
    enabled: on
    feature1: yes
    feature2: no
```

A YAML 1.1 reader takes the unquoted words in `settings` as booleans. `--normalize-values` quotes those strings.

### Every file as YAML 1.1

```bash
fyaml examples/with-booleans --yaml-version 1.1
```

```yaml
config:
  legacy:
    debug: false
    enabled: true
  settings:
    debug: false
    enabled: true
    feature1: true
    feature2: false
```

## Files

**`config/settings.yml`:**

```yaml
debug: off
enabled: on
feature1: yes
feature2: no
```

**`config/legacy.yml`:**

```yaml
%YAML 1.1
---
debug: off
enabled: on
```

## Conversions

When a document is read as YAML 1.1, unquoted values convert as follows:

| Input               | Output  |
| ------------------- | ------- |
| `on`, `On`, `ON`    | `true`  |
| `off`, `Off`, `OFF` | `false` |
| `yes`, `Yes`, `YES` | `true`  |
| `no`, `No`, `NO`    | `false` |
| `y`, `Y`            | `true`  |
| `n`, `N`            | `false` |

Quoted strings (e.g. `"on"`, `'yes'`) stay strings. Mapping keys use the same rule. A mapping key read as a YAML 1.1 boolean still converts, and fyaml warns with the file and line. Values do not produce that warning.

## Notes

- Packed output has no `%YAML` header, so a boolean read as YAML 1.1 is written as `true` or `false`.
- `--yaml-version 1.2` ignores headers and leaves `yes` as a string.
- `--convert-booleans` is an alias for `--yaml-version 1.1`.
