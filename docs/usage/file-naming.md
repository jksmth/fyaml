# File Naming

## Supported Extensions

fyaml processes files with these extensions:

- `.yml`
- `.yaml`
- `.json`

You can mix these file types in the same directory structure. JSON files must be valid JSON (not JSON5 or other variants) and must have a top-level object (map), just like YAML files.

## Ignored Files

fyaml automatically ignores:

- Files and directories starting with `.` (dot files)
- Files without supported extensions
- Directory symlinks (they are not followed)
- Sockets, FIFOs, and device files

## File Name to Key Mapping

Only files lose their extension. The filename without that extension becomes the key in the output:

- `item1.yml` → key: `item1`
- `entity-item.yaml` → key: `entity-item`
- `config.json` → key: `config`
- `h.j.yml` → key: `h.j`

Directory names are kept whole, including any dots:

- `v1.0/` → key: `v1.0`
- `a.b.c/` → key: `a.b.c`
- `1.0/` → key: `'1.0'`

A name that YAML would read as a boolean, null, or number is quoted in the packed file, so `no.yml` becomes `'no':` by default. `--quote` chooses those quotes. The same rule applies to directory names, in both canonical and preserve mode.

**Exceptions:**

- Root-level files: filename is ignored, contents merge directly
- `@` files: `@` prefix is removed, contents merge into parent

## Special Characters

File and directory names can contain hyphens, underscores, numbers, and mixed case. Special characters are preserved in the output key:

- `entity-item.yml` → key: `entity-item`
- `entity_item.yml` → key: `entity_item`
- `ItemV2.yml` → key: `ItemV2`

## File Name Collisions

If you have files with the same name but different extensions in the same directory (e.g., `item1.yml`, `item1.yaml`, `item1.json`), they all produce the same key. The last one processed will overwrite previous ones. Files are processed in alphabetical order (see [Directory Structure Rules](directory-structure.md) above). fyaml prints one warning per key that names every file and says that later files win. `@` files and root-level files with the same name and different extensions get the same warning: they merge into the parent map, and the file name is not a key. **Use a consistent extension throughout your project to avoid collisions.**

```
[WARN] d/item.json, d/item.yaml and d/item.yml all set key "item"; they are merged in that order, later files win
```

## Symlinks

Directory symlinks are not followed. The directory they point at is not packed, whether that directory is inside or outside the pack directory.

A file symlink is filtered by the link's own name, with the same dotfile and extension rules as a regular file. `notes.txt` and `.secret.yml` are skipped. `alias.yml` is packed, and the output key comes from the link's name and its place in the tree. The file name of the target is not the key.

fyaml follows a chain of symlinks and packs the final target when that resolved path is inside the pack directory. The pack directory is resolved too, so packing through a symlinked parent (for example macOS `/tmp` → `/private/tmp`) still treats files inside the directory as inside.

A target outside the pack directory fails the pack:

```text
symlink leak.yml points outside the pack directory (/tmp/fyaml-secret.yml); use --follow-external-symlinks to allow
```

`--follow-external-symlinks` opts in to packing those outside targets. It applies to tree files only. `!include`, `!include-text`, and `<<include()>>` are unchanged.

A dangling file symlink fails the pack with an error that names the link:

```text
symlink gone.yml is broken: target /path/to/missing.yml does not exist
```

That error is the same when `--follow-external-symlinks` is set. Sockets, FIFOs, and device files are skipped, including when a file symlink's final target is one of them.
