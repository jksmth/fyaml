# Prometheus alert rules

Team rule files packed into the one `groups:` document Prometheus, mimirtool, and Grafana provisioning load.

## What each piece does

`teams/*.yml` is one group: a map with `name`, `interval`, and `rules`.

`shared/labels.yml` is the shared label map. Every rule uses `labels: !include ../shared/labels.yml`, so severity, env, and notify stay in one place.

`rules/prometheus.yml` is the file you pack. `groups:` has to be a list. fyaml packs maps, and when two files set the same sequence it keeps the later one, so the list is built here with one `!include` per team. `--chroot .` lets that file include `teams/` and `shared/`, which sit outside `rules/` and are not packed as extra keys.

`--mode preserve` keeps the comment and the authored key order (`name` before `interval`, `expr` before `annotations`). `--mode canonical` sorts keys and drops comments.

## Pack

From this directory:

```bash
fyaml rules --chroot . --enable-includes --mode preserve -o rules.yml
fyaml rules --chroot . --enable-includes --mode preserve -o rules.yml --check
promtool check rules rules.yml
```

`--check` exits 0 when `rules.yml` already matches this compile, and exits 2 when it has drifted.
