# Contributing to fyaml

Thank you for your interest in contributing to fyaml!

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR_USERNAME/fyaml.git`
3. Create a branch: `git checkout -b your-feature-name`

## Development

### Prerequisites

- Go 1.25 or later
- Make (optional, for convenience commands)
- dprint (for formatting Markdown, YAML, JSON, Dockerfiles) - [Install](https://dprint.dev/install/)
- pre-commit (optional, for git hooks) - `pip install pre-commit` or `brew install pre-commit`

### Building

```bash
go build .
```

Or use the Makefile:

```bash
make build
```

### Testing

```bash
go test ./...
```

Or:

```bash
make test
```

### Linting

The CI uses `golangci-lint`. Run locally:

```bash
golangci-lint run
```

Or:

```bash
make lint
```

### Formatting

Format Markdown, YAML, JSON, and Dockerfiles:

```bash
make format
```

Or check formatting without modifying files:

```bash
make format-check
```

### Pre-commit Hooks

Install pre-commit hooks to automatically format and lint before commits:

```bash
pre-commit install
```

This will run formatting checks, linting, and other validations before each commit.

## Code Style

- Follow standard Go formatting (`gofmt`/`goimports`)
- Format Markdown, YAML, JSON, and Dockerfiles with `dprint` (run `make format`)
- Run `go vet` before committing
- Ensure all tests pass
- Add tests for new functionality
- Keep code simple and focused (this is intentionally "boring" software)

## Submitting Changes

1. Ensure all tests pass
2. Run the linter: `golangci-lint run`
3. Format code and docs: `make format`
4. Update documentation if needed
5. Submit a pull request with a clear description

## Release branches

`main` uses normal versioning. The next breaking change is a `2.0.0` release pull request, and a maintainer merges it by hand. `release-1.x` is the v1 maintenance branch: it only takes cherry-picked critical fixes and releases `v1.18.x` patches.

1. Fix on `main` first and merge that pull request.
2. Cherry-pick that pull request onto `release-1.x`.
3. release-please opens the 1.x release pull request against `release-1.x`.
4. The release pull request auto-merges once checks pass, the same as a patch release on `main`, because `release-1.x` always bumps the patch. That tags `v1.18.x`.

Cherry-pick the fix, not the changelog or manifest updates from `main`.

A `v1.18.x` release is published to GitHub, Docker, and Homebrew, and it does not replace `latest`. Docker gets the version tags plus `1` and `1-alpine`. Homebrew gets a `fyaml@1` cask in `jksmth/homebrew-tap` and does not change the `fyaml` cask. Stable releases from `main` keep updating the `fyaml` cask and the Docker `latest` tags, and they also publish a floating major tag (`2` and `2-alpine` after `2.0.0`). After a maintenance release, the release workflow points GitHub Latest at the highest published stable semver tag, so a `v1.18.x` patch does not replace a newer stable release from `main`. When no newer stable release exists, that maintenance release stays Latest.

## Documentation

The docs site at https://jksmth.github.io/fyaml/ is versioned with [mike](https://github.com/jimporter/mike) and published to the `gh-pages` branch. GitHub Pages must be set to **Deploy from a branch: `gh-pages` / `(root)`**.

| Source | Version | Alias | URL |
| --- | --- | --- | --- |
| `main` | `2.x` | `latest` | https://jksmth.github.io/fyaml/2.x/ and https://jksmth.github.io/fyaml/latest/ |
| `release-1.x` | `1.x` | none | https://jksmth.github.io/fyaml/1.x/ |

The site root redirects to `latest`, which is the `2.x` docs from `main`. `mkdocs.yml` sets `extra.version.default: latest` so Material treats that alias as the current version.

Pushes to `main` that change `docs/`, `mkdocs.yml`, `docs/requirements.txt`, or `.github/workflows/docs.yml` deploy `2.x` and point `latest` at it. The same workflow on `release-1.x` deploys `1.x` and does not change `latest` or the default redirect. The `release-1.x` job runs only after that workflow file, `mkdocs.yml`, and `docs/requirements.txt` are present on `release-1.x`.

Pull requests that touch those files run `mkdocs build`. They do not deploy.

Preview locally:

```bash
pip install -r docs/requirements.txt
mkdocs serve
```

To inspect the published versions after a deploy:

```bash
mike list
mike serve
```

## Project Philosophy

fyaml is intentionally minimal and focused:

- **Spec-first** - Implements the FYAML specification exactly
- **Deterministic** - Identical input always produces identical output
- **No templating** - This is a structural compiler, not a programming language
- **Vendor-neutral** - Works with any YAML-based system

When proposing changes, please consider whether they align with these principles.

## Extensions

fyaml implements the FYAML specification exactly, but may include extensions that enhance functionality without breaking spec compliance.

**Guidelines for Extensions:**

- Extensions must be **opt-in** or clearly marked as non-spec behavior
- Extensions must not break spec-compliant behavior when disabled or not used
- Extensions should be clearly documented as such in the README
- When proposing extensions, explain how they enhance rather than replace spec behavior

**Example:** JSON support is an extension that:

- Accepts `.json` files in addition to `.yml`/`.yaml` (opt-in via file extension)
- Provides `--format json` output option (opt-in via flag)
- Default behavior remains spec-compliant (YAML-only input/output)

## Questions?

Open an issue for discussion.
