# fyaml Documentation

**Compile a folder tree of YAML files into one file.**

## The Problem

You need one giant YAML file — CircleCI config, GitHub Actions workflows, Prometheus alert rules, Grafana dashboards, Kubernetes manifests — but editing thousands of lines in one file is painful. Merge conflicts. Hard to review. Easy to break.

## The Solution

Split the config across a folder tree. `fyaml` compiles it back into one file.

![fyaml demo](demo/demo.gif)

## Quick Start

### Install

```bash
# Homebrew (macOS/Linux)
brew install jksmth/tap/fyaml

# Go
go install github.com/jksmth/fyaml/v2/cmd/fyaml@latest

# Quick install script (Linux/macOS)
curl -sSL https://raw.githubusercontent.com/jksmth/fyaml/main/install.sh | bash

# Docker
docker run --rm -v $(pwd):/workspace ghcr.io/jksmth/fyaml:latest pack /workspace/config
```

### Use it

```bash
# Pack a directory
fyaml config/

# Write to a file
fyaml config/ -o packed.yml

# Check if output matches existing file (exits 2 if different)
fyaml config/ -o packed.yml --check

# Print a unified diff when the file is out of date
fyaml config/ -o packed.yml --check --diff
```

## Key Features

- **Directory structure → YAML structure**: Maps directory structure directly to YAML structure
- **Split large configs**: Break down thousands of lines into small, focused files
- **Deterministic output**: Choose between canonical mode (sorted keys, values as written, no comments) or preserve mode (authored order and comments). See [Output Modes](usage/output-modes.md) for details.
- **Cross-file YAML anchors**: Share anchors across files with `--anchors file`, `folder`, or `global` (default `global`; see [YAML Anchors and Aliases](usage/anchors-aliases.md))
- **No logic or templating**: Pure structure compilation, no execution model
- **JSON support**: Accepts JSON input and can output JSON

Small files, includes, and cross-file anchors, packed into one workflow. [See it in action](usage/file-includes.md).

## How It Works

- Directory names become map keys
- File names (without extension) become nested keys
- Files starting with `@` merge into the parent directory
- Root-level files merge directly into the output
- File symlinks pack when the target stays inside the directory. Outside targets require `--follow-external-symlinks`. Directory symlinks are not followed. See [Symlinks](usage/file-naming.md#symlinks).
- Output is deterministic. See [Output Modes](usage/output-modes.md) for details on canonical vs preserve modes

## Example

Given this directory structure:

```
config/
  entities/
    item1.yml
    item2.yml
```

**`entities/item1.yml`:**

```yaml
entity:
  id: example1
  attributes:
    name: sample name
```

**`entities/item2.yml`:**

```yaml
entity:
  id: example2
  attributes:
    name: another name
```

Running `fyaml config/` produces:

```yaml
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

For more examples, see the [Usage Guide](usage/basic-usage.md) or [Examples](examples.md).

## When to Use fyaml

Use fyaml when:

- ✅ You need to produce a single YAML or JSON file
- ✅ The configuration is large enough to benefit from structure
- ✅ Readable diffs and predictable output matter
- ✅ You want organization without adding logic

fyaml is **not** a good fit if you need:

- ❌ Conditionals
- ❌ Loops
- ❌ Variable resolution
- ❌ Runtime behavior

Those concerns are better handled by other tools.

Edit one small file, and the packed diff stays one line. [See it in action](usage/output-modes.md).

## Documentation

- **[Installation](installation.md)** - How to install fyaml
- **[Usage Guide](usage/index.md)** - Basic usage, common patterns, and limitations
- **[Examples](examples.md)** - Detailed examples with outputs
- **[Command Reference](reference.md)** - Complete command and flag reference
- **[API Reference](api.md)** - Go library API documentation

For quick installation without Go, see [Installation - Quick Install](installation.md#quick-install-linuxmacos) or [Installation - Docker](installation.md#docker).

## Learn More

- View the [FYAML Specification](https://github.com/CircleCI-Public/fyaml/blob/master/fyaml-specification.md)
- Check out the [examples directory](https://github.com/jksmth/fyaml/tree/main/examples) in the repository
- See the project [README](https://github.com/jksmth/fyaml#readme) for overview and quick start
- Report issues or contribute on [GitHub](https://github.com/jksmth/fyaml)
