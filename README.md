# fyaml

[![CI](https://github.com/jksmth/fyaml/actions/workflows/ci.yml/badge.svg)](https://github.com/jksmth/fyaml/actions/workflows/ci.yml)
[![CodeQL](https://github.com/jksmth/fyaml/actions/workflows/codeql.yml/badge.svg)](https://github.com/jksmth/fyaml/actions/workflows/codeql.yml)
[![codecov](https://codecov.io/gh/jksmth/fyaml/graph/badge.svg?token=YZOTQL769O)](https://codecov.io/gh/jksmth/fyaml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/jksmth/fyaml/badge)](https://securityscorecards.dev/viewer/?uri=github.com/jksmth/fyaml)
[![Signed Releases](https://img.shields.io/badge/releases-signed-green)](https://github.com/jksmth/fyaml#verification)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Release](https://img.shields.io/github/v/release/jksmth/fyaml?include_prereleases&sort=semver)](https://github.com/jksmth/fyaml/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/jksmth/fyaml/v2.svg)](https://pkg.go.dev/github.com/jksmth/fyaml/v2)

**Compile a folder tree of YAML files into one file.**

📖 [Documentation](https://jksmth.github.io/fyaml/) • 🚀 [Installation](https://jksmth.github.io/fyaml/installation/) • 📚 [Usage Guide](https://jksmth.github.io/fyaml/usage/) • 🐛 [Issues](https://github.com/jksmth/fyaml/issues)

---

## The Problem

You need one giant YAML file — CircleCI config, GitHub Actions workflows, Prometheus alert rules, Grafana dashboards, Kubernetes manifests — but editing thousands of lines in one file is painful. Merge conflicts. Hard to review. Easy to break.

## The Solution

Split the config across a folder tree. `fyaml` compiles it back into one file.

<table>
<tr>
<td width="50%">

**Before: One giant file**

```
config.yml  (1000+ lines)
```

</td>
<td width="50%">

**After: Organized folders**

```
config/
  alerts/
    disk.yml
    memory.yml
  dashboards/
    overview.yml
    details.yml
```

</td>
</tr>
</table>

Run `fyaml config/` → produces one `config.yml` with everything merged.

`fyaml unpack FILE DIR` does the reverse first pass: it splits a YAML file into a folder tree that `pack` can render back. See [Unpack a YAML File](docs/usage/unpack.md).

---

## Demo

![fyaml demo](docs/demo/demo.gif)

---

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

### Example

**Directory structure:**

```
config/
  services/
    api.yml
    worker.yml
```

**`services/api.yml`:**

```yaml
service:
  name: api
  port: 8080
```

**`services/worker.yml`:**

```yaml
service:
  name: worker
  replicas: 3
```

**Result** (`fyaml config/`):

```yaml
services:
  api:
    service:
      name: api
      port: 8080
  worker:
    service:
      name: worker
      replicas: 3
```

---

## Why fyaml?

**Use fyaml when:**

- ✅ You need to produce a single YAML file
- ✅ Your config is big enough to split up (hundreds or thousands of lines)
- ✅ You want predictable, deterministic output
- ✅ You want structure without logic/templating

**Don't use fyaml if you need:**

- ❌ Conditionals, loops, or variables (use a template language)
- ❌ Schema validation (use a linter)
- ❌ Kubernetes-specific abstractions (see alternatives below)

---

## Why not X?

| Tool | When to use it instead |
|------|------------------------|
| **yq** | Querying/transforming YAML. `yq` is a Swiss army knife for YAML manipulation. Use it when you need to extract, filter, or transform existing YAML. `fyaml` is focused on compiling a directory tree into one file. |
| **kustomize** | Managing Kubernetes manifests with overlays and patches. If you're working exclusively with k8s and need base/overlay patterns, kustomize is built for that. `fyaml` is simpler and works with any YAML (not just k8s). |
| **helm** | Templating Kubernetes resources with conditionals and variables. Use helm when you need logic (if/else, loops, etc.). `fyaml` has no templating — it's pure structure. |
| **cue** | Type-safe configuration with validation and constraints. CUE is a full configuration language with schema enforcement. `fyaml` is a simple compiler with no type system. |
| **ytt** | Kubernetes-focused templating with overlays. Similar tradeoffs to kustomize/helm. Use ytt if you need Starlark-based templating. `fyaml` is simpler and has no logic. |

**Bottom line:** `fyaml` does one thing: compile a folder tree into one YAML file. No templating. No validation. No runtime logic. If you need those, combine fyaml with other tools (e.g., `envsubst` for variables, linters for validation).

---

## Features

- **Directory structure → YAML structure**: Folders become map keys, files become nested keys
- **Deterministic output**: Two modes — canonical (sorted keys, values as written, no comments) or preserve (keep order and comments). `--normalize-values` rewrites canonical values (`0755` as `493`)
- **YAML style**: Default output uses compact block sequences and single quotes for quotes fyaml adds. `--indent-lists` indents sequences, and `--quote legacy` or `--quote double` changes added quotes
- **No logic**: Pure structure compilation. Add templating with external tools if you need it
- **JSON support**: Read `.json` files, output JSON with `--format json`
- **Cross-file anchors**: Reference YAML anchors across files. The default `--anchors global` looks up each alias from its own document outward
- **File includes**: Use `!include` directives to share snippets across configs. Includes are on by default and stay confined by `--chroot`. Pass `--includes=false` to leave them unresolved.

Small files, includes, and cross-file anchors, packed into one workflow. [See it in action](docs/usage/file-includes.md).

For complete feature documentation, see the [Usage Guide](https://jksmth.github.io/fyaml/usage/).

---

## Installation

See the [Installation Guide](https://jksmth.github.io/fyaml/installation/) for all options (binaries, Docker, Windows, verification).

### Homebrew (recommended for macOS/Linux)

```bash
brew install jksmth/tap/fyaml
```

### Go

```bash
go install github.com/jksmth/fyaml/v2/cmd/fyaml@latest
```

### Quick Install Script (Linux/macOS)

```bash
curl -sSL https://raw.githubusercontent.com/jksmth/fyaml/main/install.sh | bash
```

Installs to `$HOME/.local/bin/fyaml` by default. Override with `DESTDIR`:

```bash
DESTDIR=/usr/local/bin curl -sSL https://raw.githubusercontent.com/jksmth/fyaml/main/install.sh | bash
```

### Docker

```bash
docker run --rm -v $(pwd):/workspace ghcr.io/jksmth/fyaml:latest pack /workspace/config
```

### Verification

All releases are signed with [cosign](https://github.com/sigstore/cosign). See [Installation - Verification](https://jksmth.github.io/fyaml/installation/#verification) for verification steps.

---

## Usage

### Basic Commands

```bash
# Pack current directory to stdout
fyaml

# Pack specific directory
fyaml config/

# Write to file
fyaml config/ -o output.yml

# Output as JSON
fyaml config/ --format json -o output.json

# Preserve authored order and comments (default is canonical: sorted keys, values as written, no comments)
fyaml config/ --mode preserve -o output.yml

# Rewrite canonical values in a standard form (0755 as 493, 1.10 as 1.1)
fyaml config/ --normalize-values

# Check if output matches existing file (exits 2 if different)
fyaml config/ -o output.yml --check

# Print a unified diff when the file is out of date
fyaml config/ -o output.yml --check --diff

# Verbose output (show files being processed)
fyaml -v config/

# Show version
fyaml --version
```

### Output Modes

- **Canonical mode (default)**: Sorts keys alphabetically, removes comments. Deterministic diffs.
- **Preserve mode**: Keeps authored key order and comments.

Edit one small file, and the packed diff stays one line. [See it in action](docs/usage/output-modes.md).

Both modes are deterministic. Use `--mode preserve` (or `-m preserve`) to preserve order and comments.

### How It Works

- Directory names → map keys
- File names (without extension) → nested keys
- Files starting with `@` → merge into parent directory
- Root-level files → merge directly into output
- File symlinks pack when the target stays inside the directory. Links that point outside fail unless `--follow-external-symlinks` is set. Directory symlinks are not followed.

For detailed rules, see [Usage Guide - Directory Structure](https://jksmth.github.io/fyaml/usage/#directory-structure-rules).

### More Examples

- [Usage Guide](https://jksmth.github.io/fyaml/usage/) — patterns, includes, anchors, limitations
- [Examples](https://jksmth.github.io/fyaml/examples/) — runnable examples
- [Command Reference](https://jksmth.github.io/fyaml/reference/) — all flags and options

---

## Using as a Library

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/jksmth/fyaml/v2"
)

func main() {
    result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
        Dir: "./config",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(string(result))
}
```

See [pkg.go.dev](https://pkg.go.dev/github.com/jksmth/fyaml/v2) for complete API documentation.

---

## About

fyaml implements the [FYAML specification](SPECIFICATION.md) created by CircleCI for their `config pack` command. The spec is also available at [github.com/CircleCI-Public/fyaml](https://github.com/CircleCI-Public/fyaml/blob/master/fyaml-specification.md).

This implementation adds optional extensions (JSON support, file includes, cross-file anchors) that enhance functionality while maintaining spec compliance. See [Extensions](#extensions) below.

**Implementation Note:** In canonical mode (default), fyaml sorts all map keys alphabetically to ensure deterministic output, and keeps scalar values as written. `--normalize-values` rewrites those values from their resolved form. Preserve mode maintains authored key order and comments. Both modes are deterministic. The FYAML specification does not mandate key ordering, so this is an implementation choice for reproducibility.

**Portions of this code are derived from the [CircleCI CLI](https://github.com/CircleCI-Public/circleci-cli), which is also licensed under the MIT License. See [NOTICE](NOTICE) for details.**

---

## Extensions

fyaml includes the following extensions beyond the FYAML specification. Most are opt-in. File includes are on by default in v2.

- **JSON Support** — Accept `.json` files and output JSON format. See [Usage Guide - Output Format](https://jksmth.github.io/fyaml/usage/#output-format).
- **File Includes** — `!include`, `!include-text`, and `<<include()>>` are processed by default. Use `--chroot` to share includes across multiple configuration directories. Pass `--includes=false` to leave those forms unresolved. This default is a v2 breaking change from v1, where includes required `--enable-includes`. See [Usage Guide - File Includes](https://jksmth.github.io/fyaml/usage/#file-includes).
- **Cross-File Anchors** — Reference anchors defined in one file from another file. The default, `--anchors global`, searches from the alias's own document outward. `--anchors document` keeps YAML's own rule. See [Usage Guide - YAML Anchors and Aliases](https://jksmth.github.io/fyaml/usage/#yaml-anchors-and-aliases).
- **YAML version** — `--yaml-version auto|1.1|1.2` (default `auto`) honors a `%YAML 1.1` header by reading YAML 1.1 booleans in that document. A mapping key read as a YAML 1.1 boolean still converts, and fyaml warns with the file and line. `--convert-booleans` is an alias for `--yaml-version 1.1`. See [Usage Guide - YAML version](https://jksmth.github.io/fyaml/latest/usage/output-format/#yaml-version).
- **@ Directory Support** — Directories starting with `@` merge into parent map, similar to `@` files. See [Usage Guide - @ Directories](https://jksmth.github.io/fyaml/usage/#-directories).

For complete documentation on all extensions, see the [Usage Guide](https://jksmth.github.io/fyaml/usage/) and [Command Reference](https://jksmth.github.io/fyaml/reference/).

---

## Exit Codes

- `0` — Success
- `1` — Pack or IO error
- `2` — `--check` mismatch (output differs from expected)

---

## Links

- [Documentation](https://jksmth.github.io/fyaml/)
- [Examples](https://jksmth.github.io/fyaml/examples/)
- [API Reference](https://pkg.go.dev/github.com/jksmth/fyaml/v2)
- [GitHub Repository](https://github.com/jksmth/fyaml)

---

## License

MIT License - see [LICENSE](LICENSE) for details.

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, testing, and contribution guidelines.
