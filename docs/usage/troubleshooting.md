# Troubleshooting

## Subcommand and Directory Name Conflicts

If you have a directory named `pack`, `unpack`, or `version`, you might encounter a conflict because these are also subcommand names. By default, `fyaml pack` will always invoke the pack subcommand, not try to pack a directory named "pack".

**Solution:** Use the `--dir` flag to explicitly specify the directory:

```bash
# Pack a directory named "pack"
fyaml --dir pack

# Pack a directory named "version"
fyaml --dir version
```

Alternatively, use relative or absolute paths:

```bash
fyaml ./pack
fyaml /path/to/pack
```

## Common Error Messages

**"pack error: failed to build filetree: ..."**

- Directory doesn't exist or path is incorrect
- Permission denied accessing the directory
- Invalid path format

**Solution:** Verify the directory path exists and you have read permissions.

**"pack error: failed to marshal tree: ..."**

- Invalid YAML/JSON syntax in one or more files
- File contains non-map top-level value (scalar or array)

**Solution:** Check the error message for the specific file path, then validate that file's YAML/JSON syntax.

**"unknown anchor \"d\" in entities/item1.yml:2:8: it is defined in @anchors.yml; use --anchors folder or --anchors global"**

- An alias refers to an anchor the current `--anchors` scope cannot see. The default scope is `global`, so this example is what `--anchors document` reports
- The message keeps the file, line, and column of the alias
- Under `document`, the hint names `--anchors file` when the definition is in another document of the same file, `--anchors folder` when it is in the same folder or a parent folder, and `--anchors global` otherwise
- Under `file` or `folder`, the hint names the wider scope that can see the definition
- An alias to an anchor in an earlier document of the same file names that definition and suggests `--anchors file`

**Solution:** Re-run with a wider `--anchors` scope, or define the anchor in the same document. An anchor that no file defines reports `unknown anchor "d" in <file>:<line>:<col>: referenced`. Two definitions at the nearest level report an ambiguity error that names the alias and every candidate.

**"cannot include \"nope.txt\" at g.yml:1:4: file not found"**

- An `!include`, `!include-text`, or `<<include()>>` names a file that is not there
- The message keeps the path as written and the file, line, and column of the include
- A path with a leading `/` is looked up from the chroot root, so `cannot include "/scripts/c.yml" at g.yml:1:4: file not found` means `scripts/c.yml` is missing under that root
- Including a directory reports `is a directory`

**Solution:** Create the file, or correct the path. Relative paths are resolved from the file that contains the include.

**"cannot include \"/../x.yml\" at app.yml:1:4: path is outside the chroot /tmp/ri3"**

- The include path resolves outside the chroot boundary
- `--chroot` defaults to the pack directory

**Solution:** Move the file inside the chroot, or pass `--chroot` for a wider root that still contains the file.

**"!include at m.yml:1:4 requires --includes to process it"**

- A file contains `!include`, `!include-text`, or a `<<include(file)>>` directive, and includes were turned off with `--includes=false`
- The pack still succeeds and the include text stays in the output
- The same warning is written for `!include-text` and for a scalar that contains `<<include()>>`, including when the directive is only part of the value

**Solution:** Re-run without `--includes=false` to expand the include. Includes are on by default.

**"!Ref at template.yml:6:19 was dropped because JSON has no tags"**

- The input has a custom tag, and the output format is JSON. The value is kept without its tag

**Solution:** Use YAML output if the program that reads the file needs the tag. Otherwise no action is needed. See [Custom Tags](output-format.md#custom-tags).

**"!Defaults at a.yml:2:7 was dropped because << copies only the entries of a map"**

- A map with a custom tag is merged with `<<`, either through an alias (`<<: *base`, where `base` has the tag) or directly (`<<: !Defaults {a: 1}`). The map that contains the `<<` does not get the tag

**Solution:** If the map that contains the `<<` needs the tag, write the tag on that map too. The warning stays while the merged map has a tag.

**"!hide at a.yml:2:4: this tag is reserved for a future version of fyaml"**

- `!hide` is reserved, so fyaml does not pass it through like other custom tags

**Solution:** Rename or remove the tag.

**"expected a map, got a `<type>` which is not supported at this time for \"<filepath>\"**

- File has top-level scalar (e.g., just `hello`) or array (e.g., `- item1`) instead of a map
- Each file must start with a map/object structure

**Solution:** Wrap the content in a map. For example, change `hello` to `value: hello` or `- item1` to `items: [item1]`.

**"invalid format: <format> (must be 'yaml' or 'json')"**

- Invalid `--format` value provided

**Solution:** Use only `yaml` or `json` as the format value.

**"--check requires --output to be specified"**

- `--check` flag used without `--output`

**Solution:** Always specify `-o` or `--output` when using `--check`.

**"failed to read output file: ..."**

- Error reading file for `--check` comparison
- File may be unreadable (permission issue)

**Solution:** Check file permissions and ensure the file is readable.

**"warning: no YAML/JSON files found in directory: <path>"**

- Directory contains no `.yml`, `.yaml`, or `.json` files
- Not an error, but output will be empty/null

**Solution:** Verify you're pointing to the correct directory and that it contains YAML/JSON files.

### Invalid YAML: Anchor Ordering in Preserve Mode

**Error:** `"output YAML is invalid: unknown anchor \"<anchor_name>\": referenced"`

**When it occurs:**

- Using `--mode preserve` with `--anchors file`, `folder`, or `global` and `--format yaml`
- An alias reference (`*alias_name`) appears in the output before its anchor definition (`&anchor_name`)
- YAML requires anchors to be defined before they can be referenced

**Debugging:**

- Use `--verbose` flag to see the invalid YAML content in the error output
- This helps identify exactly where the anchor ordering issue occurs

**Solutions:**

1. **Use `@` files for anchor definitions** - Files starting with `@` are processed first alphabetically:
   ```
   config/
     @anchors.yml          # Defines all anchors (processed first)
     entities/
       item1.yml           # Uses anchors
   ```

2. **Organize files alphabetically** - Name directories/files containing anchors to sort before those using them:
   ```
   config/
     _shared/              # Underscore sorts before letters
       defaults.yml        # Anchor definitions
     entities/
       item1.yml          # Uses anchors
   ```

3. **Use canonical mode** - If file organization is difficult, use `--mode canonical` which expands aliases, avoiding ordering issues

See [Preserve Mode Validation](anchors-aliases.md#preserve-mode-validation) for detailed guidance.

## Debugging Tips

**Use verbose mode to see which files are processed:**

```bash
fyaml -v config/
```

This shows `[DEBUG] Processing: <filepath>` for each file, helping you identify:

- Which files are being read
- If files are being ignored (not shown in debug output)
- The order files are processed

**Verify directory structure:**

```bash
# List all YAML/JSON files
find config/ -type f \( -name "*.yml" -o -name "*.yaml" -o -name "*.json" \)

# Check file permissions
ls -la config/
```

**Check file syntax:**

```bash
# Validate YAML syntax
yamllint config/**/*.yml

# Or use yq to check syntax
yq eval . config/entities/item1.yml
```

**Understand unexpected output:**

1. Check if files are being processed: use `-v` flag
2. Verify file structure matches expected output structure
3. Remember that keys are sorted alphabetically in output (in canonical mode)
4. Check for `@` files that might be merging unexpectedly
5. Verify root-level files are merging as expected

**Verify includes are working:**

If includes should have been expanded, check:

- A path with a leading `/` resolves from the chroot root; any other path is relative to the file containing the include
- Included files exist and are within the chroot boundary (defaults to pack directory, or set via `--chroot`)
- Include syntax is correct (`!include`, `!include-text`, or `<<include()>>`)
- If including from outside the pack directory, use `--chroot` to set the security boundary

**Check for file name collisions:**

Files with the same name but different extensions (e.g., `item1.yml` and `item1.yaml`) produce the same key. The last one processed overwrites previous ones. fyaml warns and names every file. Use a consistent extension throughout your project.

**"tag !Foo at @one.yml:1:1 is replaced by !Bar at @two.yml:1:1"**

- Two files merged the same map or key, and each had a different custom tag. The later tag wins

**Solution:** Use one tag for that map or key, or keep the tag only on the later file.

## Next Steps

- See [Examples](../examples.md) for detailed examples
- Review [Command Reference](../reference.md) for all options
