# Limitations

## File Content Requirements

Each YAML/JSON file must contain a map (object/dictionary) at the top level. The file itself must be a map, but nested values within that map can be any YAML type (scalars, arrays, nested maps, etc.).

**Supported:**

```yaml
# ✅ Top-level is a map
entity:
  id: example1
  attributes:
    name: sample name
    tags: [tag1, tag2] # Array nested in map
    settings: # Nested map
      timeout: 30
```

**Not supported:**

```yaml
# ❌ Top-level is a scalar
hello

# ❌ Top-level is an array
- item1
- item2
```

If you attempt to pack a file containing a top-level scalar or array, fyaml will return an error. A file whose top level is a list prints:

```
Error: pack error: failed to marshal tree: expected map for document 1, got 2 in <filepath>
```

`<filepath>` is the full path to the file. A top-level scalar uses the same message with `got 8`.

## YAML Anchors and Aliases

YAML anchors (`&anchor`) and aliases (`*alias`) use local-first lookup by default (`--anchors global`). `--anchors document` keeps YAML's rule and resolves them **within each individual document**. See [YAML Anchors and Aliases](anchors-aliases.md).

**Preserve Mode Constraint:** When using `--mode preserve` with `--anchors file`, `folder`, or `global`, anchor definitions must appear before their aliases in the output. If aliases appear first, fyaml will return an error. Folder-scoped reuse of a name can also fail when the packed YAML would read back differently. See [Preserve Mode Validation](anchors-aliases.md#preserve-mode-validation) for details on how to organize files to avoid this issue.

## Large Files

fyaml processes files in memory. For very large files (hundreds of MB), this could consume significant memory. However, for typical configuration files (KB to low MB range), performance is excellent. Keep individual files focused and reasonably sized.
