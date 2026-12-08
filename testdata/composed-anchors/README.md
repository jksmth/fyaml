# Composed Anchors Test

This test verifies that **alias resolution inside anchor nodes** works when one anchor references another.

## Test Scenario

An anchor node may contain an alias to another anchor. The alias-data plugin resolves that alias while the file is parsed, using the tree-wide registry.

### Test Files

1. **`shared/templates/base.yml`**: Defines a base anchor `&base_template` with common properties (timeout, retries, enabled, metadata).

2. **`shared/templates/item-template.yml`**: Defines a composed anchor `&item_template` that references the base anchor using a merge key (`<<: *base_template`). The plugin resolves `*base_template` from the registry, so the composed anchor includes the base template's content.

3. **`entities/item1.yml`**: Uses the composed anchor (`*item_template`) to verify that cross-file anchor resolution works with composed anchors.

## What This Tests

- **Automatic Alias Resolution**: When `item_template` is parsed, `<<: *base_template` resolves through the anchor plugin because `&base_template` is already in the tree-wide registry. The registry node is handed to the parser as-is.

- **Cross-File Resolution**: The final output should show that `*item_template` resolves correctly with all the merged content from `base_template`.

## Expected Behavior

- **Canonical Mode**: Aliases are fully expanded. The `item_template` should contain all properties from `base_template` merged with its own properties.
- **Preserve Mode**: Anchor references in the packed output are preserved. The composed anchor is still resolved while parsing, so the document can be marshaled without an unresolved reference.
