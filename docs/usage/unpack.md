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
- Quote a key that contains dots: `config["app.yaml"]`.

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

`--dry-run` prints the planned tree and summary and writes nothing. The file extension comes from the input (`.yml` or `.yaml`).

## Destination files

Unpack refuses a destination that already exists and is not empty. `--force` allows that destination. Unpack then writes only the planned files. It does not delete anything already in the directory. If a planned path already exists, unpack overwrites that file and reports `overwrote PATH`.

## What stays in the parent file

Unpack splits only map values. These stay in the parent `@` file and are reported as `kept PATH: reason`:

- scalars and lists
- a map that carries an anchor on the node itself
- a key with a head, line, or foot comment, or a value node with such a comment (`kept jobs.lint: has a comment that a folder can't hold`)
- comments deeper inside a value survive and do not block a split
- a key that is unsafe as a file name (`/`, `\`, empty, leading `@` or `.`, `.` or `..`, NUL)
- a non-string key
- keys that collide case-insensitively with a sibling
- a key whose quoting or style can't be kept in a file name (`kept jobs.quoted: its quoting can't be kept in a file name`)
- a key whose `!!str` tag can't be kept in a file name (`kept jobs.tagged: its tag can't be kept in a file name`)
- a plain key that a file name would quote (`kept jobs.on: a file name would quote this key`)
- an empty map (`kept a.e: empty map`)
- a flow-style map that would become a file (`kept a.f: flow style can't be kept in a file`) or a folder (`kept a: flow style can't be kept in a folder`)
- an explicit `!!map` tag on a map that would become a file (`kept a.t: a !!map tag can't be kept in a file`)
- an explicit tag on a map that would become a folder (`kept a: its tag can't be kept in a folder`)
- a map with no map children to split

List splitting will be added later. Paths such as `groups[name]`, `rules[labels.severity]`, and `items[]` already parse, and unpack rejects them until that support lands. Lists are never split unless asked. The later form writes `@` files with a numeric order prefix so list order can pack back.

An empty file is an error, and unpack writes nothing:

```
cannot unpack FILE: it is empty
```

A `--split` pattern that matches nothing is an error, and the message names the pattern.

A top-level list or scalar is an error, and unpack writes nothing:

```
cannot unpack FILE: the top level is a list, and fyaml folders need a map at the top
cannot unpack FILE: the top level is a scalar, and fyaml folders need a map at the top
```

## Reordering

Pack walks files in name order. Splitting `jobs` whose keys are `lint`, `test`, `build` packs them back as `build`, `lint`, `test`. Unpack allows that and reports `jobs: keys will be packed in file name order`.

## Self-check

Before writing anything, unpack packs the planned tree with the same options as `fyaml pack DIR -m preserve` and compares it with fyaml's preserve-mode rendering of the input. If they differ, unpack writes nothing and reports the first differing line.

The summary ends with the flags needed to pack the tree back. Preserve mode is required to keep comments and order. Anchors default to `global`, so cross-file aliases pack back with no extra anchors flag.

## What is normalised

Byte identity with a handwritten file is not the guarantee. Preserve-mode pack already normalises:

- blank lines are dropped
- `#` comment spacing is normalised
- a leading `---` is dropped
- indentation follows pack's default indent

Flow style is kept. The honest guarantee is: unpack, then pack with `-m preserve`, matches fyaml's preserve-mode rendering of the input.

`!include`, `!include-text`, and `<<include()>>` are never reconstructed. If the input still contains those forms, pack the tree back with `--includes=false` so they stay unresolved.

## Not supported yet

- JSON input
- multi-document input
- list splitting (needs sequence-append)
- reconstructing `!include`
- expanding aliases
- escaping unsafe file names
