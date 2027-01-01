# Unpack a YAML File

`fyaml unpack` splits an existing YAML file into a folder tree that `pack` can render back. It is a best-effort first pass: it splits what it can, leaves the rest in the parent `@` file, and always checks the result before writing.

```bash
fyaml unpack workflow.yml workflow/ --split jobs
fyaml pack workflow/ -m preserve
```

## What unpack writes

With no `--split`, each top-level map is split one level. `--split PATH` is repeatable and is the only splitting control.

- Paths are dotted, matching how pack turns folders into keys.
- Each segment is an exact key or `*`, which matches exactly one level.
- Quote a key that is empty or contains `.`, `[`, `]`, `*`, or a quote: `config["app.yaml"]`. Use single quotes around a key that contains `"`. A key that contains both kinds of quote can't be selected.
- `Kept.Path` uses `--split` syntax when the key is a selectable scalar. Otherwise the path is display-only: an alias key, a key that is not a scalar, or a key that contains both kinds of quote.

```bash
# One file per job
fyaml unpack ci.yml ci/ --split jobs

# Also split inside each job
fyaml unpack ci.yml ci/ --split 'jobs.*'

# Split one level inside each service environment
fyaml unpack compose.yml compose/ --split 'services.*.environment'
```

`--split 'services.*.environment'` opens `services`, then each service, then splits that service's `environment` map one level. Map values under `environment` become files. Scalars and lists stay in the parent `@` file.

```yaml
# compose.yml
services:
  web:
    image: nginx
    ports:
      - "80:80"
    environment:
      APP_ENV:
        value: production
      LOG_LEVEL:
        value: info
  db:
    image: postgres
    environment:
      POSTGRES:
        password: secret
```

```
compose/
└── services/
    ├── db/
    │   ├── @.yml
    │   └── environment/
    │       └── POSTGRES.yml
    └── web/
        ├── @.yml
        └── environment/
            ├── APP_ENV.yml
            └── LOG_LEVEL.yml
```

`services/web/@.yml` keeps `image` and `ports`. `services/web/environment/APP_ENV.yml` holds the `APP_ENV` map.

Root-level files merge when packed, so a top-level map becomes a folder (`jobs/`), not `jobs.yml`. Nested maps become files (`jobs/build.yml`).

`--dry-run` prints the planned tree and summary and writes nothing. It runs the same destination checks as a write: the destination must be a new or empty folder, and it must not be a symlink. Unpack always writes lowercase `.yml` or `.yaml`, matching the input's family. `in.YML` writes `@.yml` and `jobs/build.yml`.

## Destination files

Unpack writes only to a new or empty destination folder. A destination that already exists and is not empty is an error:

```
destination out is not empty: choose an empty or new folder
```

Unpack refuses a destination that is a symlink. Writes go through the destination directory. Each file is created exclusively, so unpack never replaces a file. If a file appears at a planned path after the destination check, unpack stops with an error naming that file, and removes only the files and folders it created. Concurrent unpack runs on the same destination are unsupported.

## What stays in the parent file

Unpack splits only map values. Every key left in a parent `@` file, at the root and at every opened nested level, stays there. `UnpackResult.Kept` lists each one. The summary prints `kept PATH: reason` for a surprising stay, such as a comment, an unsafe name, a collision, a non-string key, an empty map, an anchor, alias order, or a key or value style a file or folder can't hold. Expected stays such as a scalar, a list, an alias, an unselected key, a map with no map children, or a map whose children could not be split stay in `Kept` and in `--verbose` debug output:

- scalars and lists
- a map that carries an anchor on the node itself
- a key with a head, line, or foot comment, or a value node with such a comment (`kept jobs.lint: has a comment that a file or folder can't hold`)
- a map whose comments would not all survive in a file of its own, such as two trailing comments at different indentations (`kept jobs: a folder would lose a comment inside it`). Other comments inside a value do not block a split
- a key that is unsafe as a file name (`/`, `\`, empty, leading `@` or `.`, `.` or `..`, NUL, a trailing space or dot, a Windows reserved name such as `CON` or `COM1`, or a file name whose key plus extension is longer than 255 bytes). On Windows this also covers `<`, `>`, `:`, `"`, `|`, `?`, and `*`, so a key such as `build:linux` splits on Linux and macOS but stays in the parent file on Windows
- a non-string key
- keys that collide case-insensitively with a sibling (`kept jobs.Build: case-insensitive collision with build`)
- a key such as `foo` beside `foo.yml`, because the file for one could have the same path as the folder for the other
- keys that are the same as a sibling after Unicode normalisation (`same name as a sibling after Unicode normalisation`)
- a key whose quoting or style can't be kept in a file name (`kept jobs.quoted: its quoting can't be kept in a file name`)
- a key whose `!!str` tag can't be kept in a file name (`kept jobs.tagged: its tag can't be kept in a file name`)
- a plain key that a file name would quote (`kept jobs.on: a file name would quote this key`)
- an empty map that would become a file or a folder (`kept a.e: empty map`)
- a flow-style map that would become a file (`kept a.f: flow style can't be kept in a file`) or a folder (`kept a: flow style can't be kept in a folder`)
- an explicit `!!map` tag on a map that would become a file (`kept a.t: a !!map tag can't be kept in a file`)
- an explicit tag on a map that would become a folder (`kept a: its tag can't be kept in a folder`)
- a map with no map children to split
- a map that stayed whole because none of its children could be split (`kept jobs: no child could be split`)

List splitting will be added later. Paths such as `groups[name]`, `rules[labels.severity]`, and `items[]` already parse, and unpack rejects them until that support lands. Lists are never split unless asked. The later form writes `@` files with a numeric order prefix so list order can pack back.

An empty file is an error, and unpack writes nothing:

```
cannot unpack FILE: it is empty
```

A key that appears twice in one map is an error, at any depth. Unpack rejects what either pack mode would: `1` and `0x1` are the same key in preserve mode, and `1` and `"1"` are the same key in canonical mode.

```
cannot unpack FILE: line 4:3: mapping key "build" already defined at line 2
```

A `--split` pattern that matches nothing is an error, and the message names the pattern.

A top-level list or scalar is an error, and unpack writes nothing:

```
cannot unpack FILE: the top level is a list, and fyaml folders need a map at the top
cannot unpack FILE: the top level is a scalar, and fyaml folders need a map at the top
```

## Reordering

Pack order at every level is the order pack walks that folder: children sorted by path. `@.yml` sorts after names that start with a digit or `-`, and before letters and `_`. Splitting `jobs` whose keys are `lint`, `test`, `build` packs them back as `build`, `lint`, `test`. Unpack allows that and reports `jobs: keys will be packed in file name order`, or `top level: keys will be packed in file name order` for the top-level map. A level is reported only when that packed order differs from the input. `--split jobs.build` with `jobs` keys `build`, `test` reports `jobs` reordered, because `test` stays in `jobs/@.yml` and packs before `build/`. A kept `alpha` plus an extracted `zeta` does not reorder. A kept `name` plus an extracted `1build` does reorder, because `1build.yml` packs before `@.yml`.

## Self-check

Before writing anything, unpack packs both the planned tree and the input, in two modes, and compares them:

- **Preserve mode** must match byte for byte, covering comments, styles, and key order. On a map reported as reordered, the expected order is the one pack uses. A trailing comment may come back at another indentation, as described under [What is normalised](#what-is-normalised).
- **Canonical mode** must match byte for byte. It expands aliases, so it catches an alias that would read a different anchor with the same name.

If either differs, unpack writes nothing and reports the first differing line.

Unpack reads the input the way pack does, including a `%YAML` directive. `--yaml-version` accepts `auto`, `1.1`, and `1.2`, the same values as pack. The default is `auto`.

The summary ends with the flags needed to pack the tree back. Preserve mode is required to keep comments and order. Anchors default to `global`, so cross-file aliases pack back with no extra anchors flag.

## What is normalised

Byte identity with a handwritten file is not the guarantee. Preserve-mode pack already normalises:

- blank lines are dropped
- `#` comment spacing is normalised
- a leading `---` is dropped
- indentation follows pack's default indent
- a trailing comment can move one level deeper, for example a commented-out entry at the end of a map. Dropping the blank line after it can do this, and packing pack's own output does the same

Flow style is kept. The guarantee is: unpack, then pack with `-m preserve`, matches fyaml's preserve-mode rendering of the input, ignoring key order only on the maps unpack split.

An empty root map `{}` succeeds as a no-op. Unpack writes `@.yml` or `@.yaml`, matching the input, containing `{}` and reports `empty map: wrote @.yml` or `empty map: wrote @.yaml`.

`!include`, `!include-text`, and `<<include()>>` are never reconstructed. If the input still contains those forms, pack the tree back with `--includes=false` so they stay unresolved.

## Not supported yet

- JSON input
- multi-document input
- list splitting (needs sequence-append)
- reconstructing `!include`
- expanding aliases
- escaping unsafe file names
- concurrent unpack runs on the same destination
