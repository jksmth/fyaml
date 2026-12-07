# GitHub Actions

Six jobs, shared steps, and a permission anchor packed into the one workflow file GitHub Actions runs.

## What each piece does

`workflow/@workflow.yml` merges at the root (`@` files do not become a key). It sets `name`, `on`, and `permissions: &default_permissions`.

`workflow/jobs/*.yml` becomes the `jobs` map, one job per file. Each job (except release) reuses that anchor with `permissions: *default_permissions`. The anchor is defined in `@workflow.yml` and aliased from the job files, which needs `--enable-anchors`.

`shared/checkout.yml` and `shared/setup-node.yml` are step maps outside the pack directory. Jobs pull them in with `- !include ../../shared/checkout.yml`. `scripts/*.sh` are inlined into `run:` with `!include-text`. Both need `--enable-includes`. They live outside `workflow/` so they are not emitted as extra keys; `--chroot .` is what allows those paths.

`--mode preserve` keeps source order, so the packed file starts with `name`, `on`, then `jobs`.

## Pack

From this directory:

```bash
fyaml workflow --chroot . --enable-includes --enable-anchors --mode preserve -o ci.yml
fyaml workflow --chroot . --enable-includes --enable-anchors --mode preserve -o ci.yml --check
actionlint ci.yml
```

`--check` exits 0 when `ci.yml` already matches this compile, and exits 2 when it has drifted.
