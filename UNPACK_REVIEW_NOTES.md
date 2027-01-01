# fyaml unpack (#240): `--force` answer and fix checklist

Working notes for #240. Remove this file before merging.

## Part 1: should `unpack` have `--force` in 2.0?

**Recommendation: drop it from 2.0.** Make the destination rule "empty or new folder only". Add a flag later if a real need shows up.

### The use cases don't work well today

All of these were run against 39b52c7.

| Use case | What `--force` does now |
| --- | --- |
| Re-run with a finer split: `--split jobs`, then `--split 'jobs.*' --force` | Succeeds. The old `jobs/build.yml` stays and overrides the new `jobs/build/env.yml`, so **editing the new file changes nothing**. |
| Re-run with a coarser split: `--split 'jobs.*'`, then `--split jobs --force` | Succeeds with exit 0. `jobs.build` is now defined twice, by the new `jobs/build.yml` and the old `jobs/build/`. See below. |
| Re-run after the input lost a job | Refused, naming the stale `jobs/test.yml`. The user has to delete it by hand. |
| Unpack `workflow.yml` into the folder it is in (H1) | Succeeds. Pack still reads `workflow.yml`, which overrides the new files, so **edits to `jobs/build.yml` change nothing**. |

#### Re-running with a split that writes fewer files

Input: `jobs` with `build` (`env: {A: 1}`, `steps: {run: a}`) and `test` (`run: b`), in block style.

1. `unpack in.yml out --split 'jobs.*'` writes `jobs/build/env.yml`, `jobs/build/steps.yml` and `jobs/test.yml`.
2. `unpack in.yml out --split jobs --force` writes `jobs/build.yml`, overwrites `jobs/test.yml`, reports the two old files as `left in place`, and exits 0. The self-check passes because both copies hold the same values.

Pack then merges both copies without a warning, and the file wins where they overlap:

- Changing `A` in the old `jobs/build/env.yml` has no effect.
- **Deleting `steps` from the new `jobs/build.yml` has no effect either.** The old `jobs/build/steps.yml` puts it back.

Whether this re-run succeeds at all depends on key order in the input. With `steps` listed before `env`, the same two commands are refused, naming the old files.

So neither copy is safe to edit alone, and `left in place` is the only hint. A finer re-run leaves the folder in the same state.

### Why it happens

The cause is the same each time. The self-check proves that the folder packs to the right result *now*. It can't show that the new files are the ones pack uses, because a leftover file with the same values passes.

Without `--force` there is a simple answer for each case: delete the folder and run again, or unpack into a new folder and move the files. Git already covers undoing a mistake.

### Risk and cost

- It is the only mode that overwrites a user's files, so it needs set-aside, restore, symlink and file-type checks, and a copy of the destination for the self-check.
- That copy and the `left in place` list cover the whole destination, including `.git` (M3).
- An overwritten `0600` file becomes `0644` (M4).
- Rollback has the same flaw as M1: a failure part-way can remove files this run didn't create.
- About 330 of the 2,394 non-test lines left after the fixes are only there for `--force`: 305 in functions nothing else uses, and the rest in the option, flag, result fields, summary and branches. Dropping it also removes most of the filesystem tests.

### What #165 got wrong

- `checkDestination` returned early with `--force`, and files were written with `MkdirAll` and `Rename` on plain paths. A symlinked folder in the destination sent writes outside it.
- The self-check packed a temp folder holding only the planned files, so leftover files could change the real result while the check passed.
- Files were written one by one with no rollback, so a failure left a half-written folder.

#240 fixes those three, and that is where most of the lines went. H1 is the next problem in the same family, which suggests the feature is hard to define and not just hard to implement.

### Is adding it later additive?

Yes. Refusing a non-empty folder stays the default. `UnpackOptions.Force`, `UnpackResult.Overwritten`, `UnpackResult.LeftInPlace` and the flag can all be added in a minor release. The reverse isn't true: once 2.0 ships `--force`, tightening it is a breaking change.

### If you would rather keep it

Use one rule: **refuse when the destination holds any file pack would load that this run isn't writing**, and name those files. That turns H1 and the finer and coarser re-runs into errors that name the old files. `LeftInPlace` would then only list files pack ignores, so it could go. It saves about 60 lines, and re-running with a different split still means deleting files by hand, so the flag would mostly serve re-runs with the same split.

## Part 2: fixes

One commit per fix. Every pushed commit builds and passes `go test ./...`.

| Item | Status | Notes |
| --- | --- | --- |
| C2 self-check misses changed values | done | Compares canonical packs of both trees. The test helper decodes the source directly. |
| C1 Windows | done | Directory fsync removed. Unix-only tests are in `unpack_fs_unix_test.go`. `GOOS=windows go vet ./...` passes. |
| H2 duplicate keys | done | Rejects what either pack mode would reject: canonical compares key text, preserve compares type and value. The `duplicate-key` reason is gone. |
| M1 failed write removes files it didn't create | done | `createTree` uses exclusive create and removes only what it created. The same flaw in the `--force` rollback is left for the decision above. |
| M2 comments cause refusals | done | Byte comparison with the input in pack order. A trailing comment may move one level, as pack does to its own output. A map that would lose a comment stays whole with the `comment` reason. In a comment-heavy fuzz run, refusals fell from 340 to 47 of about 3,800, and the samples I checked were comments the parser really drops. |
| A1 reported paths | done | `joinPath` writes `config["app.yaml"]`. A test parses the result with the `--split` parser. |
| A2 reasons | done | New: `scalar`, `list`, `alias`, `no-map-children`, `non-string-key`, `name-collision`, `alias-order`. Removed: `not-a-map`. |
| A3 top-level map in the result | done | Empty path in `Splits` and `Reordered`. `RootReordered` removed. |
| A4 list-form errors | done | `ErrListSplitUnsupported` removed. The message no longer names an issue number. |
| A5 invalid input errors | done | The parser error is wrapped, so `errors.As` works. |
| Low items and dead code | done | Trailing-slash symlink, `foo` with `foo.yml`, Windows name characters, cancellation errors, quoted folder in the summary, unused helpers. |
| Docs | done | Usage, API, and reference pages, and the command help. |

Non-test lines in the unpack files: 2,748 before, 2,394 after.

### Known limits after the fixes

- A split is refused when it would make an alias read a different anchor of the same name (C2).
- A file is refused when pack itself would drop a comment from the top-level `@` file. Nothing can be kept whole above that level.

### Left alone on purpose

- H1, M3, M4 and all other `--force` behaviour, until the decision above. `checkPlannedDirs` and `checkDestSymlinks` only matter with `--force`, so they stay too.
- C3 (pack writes `null` for chained cross-file aliases) and duplicate keys in preserve-mode pack. Both go in a separate PR.

### Interaction with C3

Once C2 is fixed, `unpack` **refuses** a split that would hit C3, because the packed values really do differ. Those splits start working when C3 is fixed.
