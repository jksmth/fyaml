# Changelog

## [2.0.0](https://github.com/jksmth/fyaml/compare/v1.18.1...v2.0.0) (2027-01-02)


### ⚠ BREAKING CHANGES

* resolve include paths with a leading / from the chroot root ([#237](https://github.com/jksmth/fyaml/issues/237))
* add --anchors document|file|folder|global ([#236](https://github.com/jksmth/fyaml/issues/236))
* error when a folder and a file value set the same key ([#233](https://github.com/jksmth/fyaml/issues/233))
* write JSON keys as written in the source ([#228](https://github.com/jksmth/fyaml/issues/228))
* keep dots in directory names used as keys ([#226](https://github.com/jksmth/fyaml/issues/226))
* Default YAML output now follows go-yaml v4: block sequences are compact (`items:` then `- name: first` at the same indent as the key) and quotes that fyaml adds use single quotes (`'no'`). Library field `CompactSeqIndent` is replaced by `IndentLists` (`IndentListsOff` / `IndentListsOn`; empty means off). Pass `--indent-lists` and `--quote legacy` (library: `IndentLists: IndentListsOn`, `Quote: QuoteLegacy`) to restore v1's indented sequences and mixed quoting. `--compact-sequences=false` remains an alias for `--indent-lists`.
* `PackOptions.ConvertBooleans` is replaced by `YAMLVersion` (`auto`, `1.1`, `1.2`; unset means `auto`). The default now reads YAML 1.1 booleans in a document that declares `%YAML 1.1`, including mapping keys, and writes those booleans as `true`/`false`. A mapping key read as a YAML 1.1 boolean logs a warning with the file and line. `--convert-booleans` remains a CLI alias: true is `1.1`, false is `1.2`. Pass `--yaml-version 1.2` to keep v1's header-ignoring behaviour.
* canonical YAML now keeps custom tags, which v1 silently dropped. These are all tags except the core ones (`!!str`, `!!int`, `!!float`, `!!bool`, `!!null`, `!!timestamp`, `!!binary`, `!!map`, `!!seq` and `!!merge`), for example `!Ref`, `!vault`, `!<tag:example.com,2000:x>`, `!!set` and `!!omap`. The text and quotes of a scalar with a custom tag also stay as written. YAML parsers that reject unknown tags, such as PyYAML's `safe_load`, will fail on this output. JSON still drops the tags but now prints a warning for each. When a map with a custom tag is merged with `<<`, through an alias or directly as in `<<: !T {a: 1}`, the map it is merged into still does not get the tag, and canonical YAML and JSON now print a warning. With `--includes=false`, canonical YAML also keeps `!include` and `!include-text`. `!hide` is reserved for a future version and is now an error in every mode and format. To get untagged YAML as in v1, remove the tags from the input, or convert the JSON output with mikefarah's yq: `fyaml --format json DIR | yq -p json -o yaml`. In that output, `!!binary` and date values become strings.
* `PackOptions.MergeStrategy` is renamed to `Merge`, and `QuotePreference` is renamed to `Quote` with type `Quote`. `ParseQuotePreference` is now `ParseQuote`, and `ErrInvalidQuotePreference` is now `ErrInvalidQuote`. Unknown or empty quote values are rejected. YAML indent outside 2–9 is rejected by fyaml. On the CLI, pack flags apply only to pack commands, `--quote=` is rejected, `--dir` with an extra argument fails, `-o -` writes to stdout, boolean flags accept `--no-<name>`, and usage is printed only for usage errors.
* canonical YAML and JSON are now written from the YAML node tree, which makes some edge-case output that v1 changed, dropped or ordered at random stable instead: number, boolean and null keys merged in with `<<` keep their type instead of becoming strings; a plain `<<` used as a value stays as the string `"<<"` instead of disappearing; several date or `!!binary` keys in one map are always sorted (dates in time order, then `!!binary` keys, after strings); JSON keys that collide as text, such as `1` and `"1"`, always keep the last value; a `!!binary` key repeated across files with different quoting is written once; `0.0` and `-0.0` as the same key keep the first file's spelling; and a `.nan` key keeps its value instead of `null`. Output is otherwise unchanged.
* includes are on by default, and `PackOptions.EnableIncludes` is replaced by `PackOptions.Includes`. If you set `EnableIncludes: true`, delete the line. If you set it to false or never set it, add `Includes: fyaml.IncludesOff` to keep v1 behavior. On the command line, pass `--includes=false` to keep v1 behavior. `--enable-includes` remains a CLI-only alias for `--includes`.
* move module path to github.com/jksmth/fyaml/v2 ([#190](https://github.com/jksmth/fyaml/issues/190))

### Features

* add --anchors document|file|folder|global ([#236](https://github.com/jksmth/fyaml/issues/236)) ([8134725](https://github.com/jksmth/fyaml/commit/8134725048ecf5b30583613de3e045b6acd2c1ed))
* add fyaml unpack for maps ([#240](https://github.com/jksmth/fyaml/issues/240)) ([63ee561](https://github.com/jksmth/fyaml/commit/63ee561a195eda27dac5c2dce681d0f97ba8b24d))
* default YAML style follows go-yaml v4 ([#223](https://github.com/jksmth/fyaml/issues/223)) ([d2dbe34](https://github.com/jksmth/fyaml/commit/d2dbe34d75e998453c3375cb6c7833a3033d62c3))
* enable includes by default ([#204](https://github.com/jksmth/fyaml/issues/204)) ([4e3ab90](https://github.com/jksmth/fyaml/commit/4e3ab9014a88ee466c94e014577cbcec480d5b51))
* honor YAML 1.1 headers with --yaml-version ([#222](https://github.com/jksmth/fyaml/issues/222)) ([df40ed3](https://github.com/jksmth/fyaml/commit/df40ed3e8809a58a78d1e7103820f05ff1ee342d))
* keep custom tags in canonical output ([#211](https://github.com/jksmth/fyaml/issues/211)) ([3ddfa0d](https://github.com/jksmth/fyaml/commit/3ddfa0db192efc906697f89c46faa998020e82e0))
* move module path to github.com/jksmth/fyaml/v2 ([#190](https://github.com/jksmth/fyaml/issues/190)) ([4f4510a](https://github.com/jksmth/fyaml/commit/4f4510a065faadb475c26963e0d1cab70bfd3a32))
* resolve include paths with a leading / from the chroot root ([#237](https://github.com/jksmth/fyaml/issues/237)) ([20a6d48](https://github.com/jksmth/fyaml/commit/20a6d48ffa6b89034b36b58ec0e1ad5f5c6ea563))
* warn when same-name files or different tags merge ([#235](https://github.com/jksmth/fyaml/issues/235)) ([55ab427](https://github.com/jksmth/fyaml/commit/55ab42703c7af59fc1ebe181a7f7042eb6931076))


### Bug Fixes

* clearer include errors with location ([#239](https://github.com/jksmth/fyaml/issues/239)) ([04be26f](https://github.com/jksmth/fyaml/commit/04be26ff206c8f38bb35c0adb09fb028cc0bab90))
* compare keys by type and value in preserve mode ([#232](https://github.com/jksmth/fyaml/issues/232)) ([e1da5ac](https://github.com/jksmth/fyaml/commit/e1da5aceaa35ab199ed0c0baf15a1c9ceb325487))
* error when a folder and a file value set the same key ([#233](https://github.com/jksmth/fyaml/issues/233)) ([ad652fe](https://github.com/jksmth/fyaml/commit/ad652fefaccfbd15e00ffba6c7891d6cc7fe4c37))
* keep dots in directory names used as keys ([#226](https://github.com/jksmth/fyaml/issues/226)) ([3c9aee6](https://github.com/jksmth/fyaml/commit/3c9aee6e745046df73011748e725cafcab9e6787))
* keep every document's &lt;&lt; merge in canonical mode ([#231](https://github.com/jksmth/fyaml/issues/231)) ([ab96a69](https://github.com/jksmth/fyaml/commit/ab96a6992f1d2955c4264d1dab0d772060f6018f))
* keep every file's &lt;&lt; merge in preserve mode ([#229](https://github.com/jksmth/fyaml/issues/229)) ([4a515cf](https://github.com/jksmth/fyaml/commit/4a515cf9e18d6070494b4485aeeb9b2e87630734))
* keep file and merge tags in preserve mode ([#234](https://github.com/jksmth/fyaml/issues/234)) ([f96a405](https://github.com/jksmth/fyaml/commit/f96a405720dd9cd8953c070ea3bf63fd9f98b815))
* quote preserve-mode keys derived from file names ([#224](https://github.com/jksmth/fyaml/issues/224)) ([eafecd9](https://github.com/jksmth/fyaml/commit/eafecd963c3866b2fb2502924b7010c7b89a4a42))
* report .inf and .nan values clearly in JSON output ([#227](https://github.com/jksmth/fyaml/issues/227)) ([050d9c9](https://github.com/jksmth/fyaml/commit/050d9c92bef45163ffe031d40990de3c1f73efcf))
* resolve chained cross-file aliases and preserve duplicate keys ([#241](https://github.com/jksmth/fyaml/issues/241)) ([d340763](https://github.com/jksmth/fyaml/commit/d3407630987befdbe413848fd5989eb893a880bb))
* treat !include of an empty file as null ([#215](https://github.com/jksmth/fyaml/issues/215)) ([530dd9d](https://github.com/jksmth/fyaml/commit/530dd9de766104daed62e0c1dcd8118dc61b6ec4))
* write JSON keys as written in the source ([#228](https://github.com/jksmth/fyaml/issues/228)) ([17113b6](https://github.com/jksmth/fyaml/commit/17113b6f5249de31adbb771a8d43952b9a552bc8))


### Code Refactoring

* build canonical output from yaml nodes ([#205](https://github.com/jksmth/fyaml/issues/205)) ([01c2be2](https://github.com/jksmth/fyaml/commit/01c2be232f52f2774512d96fa6e1cee8d68164d0))
* type pack options and clean up CLI flags ([#210](https://github.com/jksmth/fyaml/issues/210)) ([b693919](https://github.com/jksmth/fyaml/commit/b6939190cde7ea21287da97eb9f160f03a062db1))

## [1.18.1](https://github.com/jksmth/fyaml/compare/v1.18.0...v1.18.1) (2026-12-21)


### Bug Fixes

* **deps:** update alpine:3.25 docker digest to deacde4 ([#183](https://github.com/jksmth/fyaml/issues/183)) ([0fd3bf4](https://github.com/jksmth/fyaml/commit/0fd3bf43e1c34e796928a73e3f035b9a6e6396cd))

## [1.18.0](https://github.com/jksmth/fyaml/compare/v1.17.12...v1.18.0) (2026-12-08)


### Features

* add --line-width flag ([#177](https://github.com/jksmth/fyaml/issues/177)) ([1be7325](https://github.com/jksmth/fyaml/commit/1be732588d3e3c9fb8bdc23721bc566643a45f4d))

## [1.17.12](https://github.com/jksmth/fyaml/compare/v1.17.11...v1.17.12) (2026-12-08)


### Bug Fixes

* **booleans:** don't convert mapping keys with --convert-booleans ([#171](https://github.com/jksmth/fyaml/issues/171)) ([b5c0eef](https://github.com/jksmth/fyaml/commit/b5c0eef23dd8731693ca808db507d134804eb643))

## [1.17.11](https://github.com/jksmth/fyaml/compare/v1.17.10...v1.17.11) (2026-12-08)


### Bug Fixes

* **output:** stop wrapping long plain scalars ([#172](https://github.com/jksmth/fyaml/issues/172)) ([541dabe](https://github.com/jksmth/fyaml/commit/541dabe907203aa8bda7d62276dafbbb8d371fdb))

## [1.17.10](https://github.com/jksmth/fyaml/compare/v1.17.9...v1.17.10) (2026-12-08)


### Bug Fixes

* correct docs and CLI help mismatches ([#162](https://github.com/jksmth/fyaml/issues/162)) ([d25edf5](https://github.com/jksmth/fyaml/commit/d25edf5f4da1bc20569d3276b721b6cf09550f31))
* **include:** expand embedded and multiple &lt;&lt;include()&gt;&gt; directives ([#166](https://github.com/jksmth/fyaml/issues/166)) ([fc24e46](https://github.com/jksmth/fyaml/commit/fc24e46cfdc4b989728635c2139c245e994cf8f8)), closes [#123](https://github.com/jksmth/fyaml/issues/123)

## [1.17.9](https://github.com/jksmth/fyaml/compare/v1.17.8...v1.17.9) (2026-12-08)


### Bug Fixes

* **parse:** accept %YAML 1.2 directives ([#160](https://github.com/jksmth/fyaml/issues/160)) ([df2f098](https://github.com/jksmth/fyaml/commit/df2f098a546b41c917ac87fdfd860958d7cdfcfd))

## [1.17.8](https://github.com/jksmth/fyaml/compare/v1.17.7...v1.17.8) (2026-12-08)


### Bug Fixes

* **output:** keep !!binary values intact in canonical YAML and JSON ([#157](https://github.com/jksmth/fyaml/issues/157)) ([26f119b](https://github.com/jksmth/fyaml/commit/26f119bd96d7c05a1c567e1175762b4d17beffbc))

## [1.17.7](https://github.com/jksmth/fyaml/compare/v1.17.6...v1.17.7) (2026-12-08)


### Bug Fixes

* **cli:** explain missing --enable-anchors and --enable-includes ([#155](https://github.com/jksmth/fyaml/issues/155)) ([b9d5b23](https://github.com/jksmth/fyaml/commit/b9d5b236383a9f60da3309e6dc5b9d859c74566f))

## [1.17.6](https://github.com/jksmth/fyaml/compare/v1.17.5...v1.17.6) (2026-12-08)


### Bug Fixes

* **include:** resolve cross-file anchors inside included files ([#153](https://github.com/jksmth/fyaml/issues/153)) ([d8d182d](https://github.com/jksmth/fyaml/commit/d8d182d01fec8a8570076b4d32253737129ed592))

## [1.17.5](https://github.com/jksmth/fyaml/compare/v1.17.4...v1.17.5) (2026-12-08)


### Bug Fixes

* **anchors:** resolve cross-file anchors with a go-yaml alias-data plugin ([#151](https://github.com/jksmth/fyaml/issues/151)) ([4034bbc](https://github.com/jksmth/fyaml/commit/4034bbccb8cf60eda154cedb871df562f7f02c0c))

## [1.17.4](https://github.com/jksmth/fyaml/compare/v1.17.3...v1.17.4) (2026-12-08)


### Bug Fixes

* **filetree:** don't follow file symlinks outside the pack directory ([#148](https://github.com/jksmth/fyaml/issues/148)) ([44e1dfa](https://github.com/jksmth/fyaml/commit/44e1dface8d2bbc4b7213ae205975c1d2f100007))

## [1.17.3](https://github.com/jksmth/fyaml/compare/v1.17.2...v1.17.3) (2026-12-08)


### Bug Fixes

* **include:** only treat ".." path elements as chroot escapes ([#146](https://github.com/jksmth/fyaml/issues/146)) ([0bba9e3](https://github.com/jksmth/fyaml/commit/0bba9e302511da0035a74d578fdffe50860ab8a8)), closes [#127](https://github.com/jksmth/fyaml/issues/127)

## [1.17.2](https://github.com/jksmth/fyaml/compare/v1.17.1...v1.17.2) (2026-12-08)


### Bug Fixes

* **include:** detect cyclic !include and report the chain ([#144](https://github.com/jksmth/fyaml/issues/144)) ([8d1da10](https://github.com/jksmth/fyaml/commit/8d1da10dbb1b2d64e842e81c235771a318d5db62)), closes [#122](https://github.com/jksmth/fyaml/issues/122)

## [1.17.1](https://github.com/jksmth/fyaml/compare/v1.17.0...v1.17.1) (2026-12-07)


### Bug Fixes

* **release:** publish homebrew cask to jksmth/homebrew-tap ([#142](https://github.com/jksmth/fyaml/issues/142)) ([0287ba8](https://github.com/jksmth/fyaml/commit/0287ba80fc2fd2a867fdd0a1726e3afeed687997))

## [1.17.0](https://github.com/jksmth/fyaml/compare/v1.16.0...v1.17.0) (2026-12-07)


### Features

* improve discoverability with Homebrew tap, better README, and demo GIF ([#133](https://github.com/jksmth/fyaml/issues/133)) ([1d06c1c](https://github.com/jksmth/fyaml/commit/1d06c1cd695e0e27a8b4c400ff414d843163fd58))

## [1.16.0](https://github.com/jksmth/fyaml/compare/v1.15.4...v1.16.0) (2026-12-04)


### Features

* upgrade to go-yaml v4.0.0 with full API migration ([#119](https://github.com/jksmth/fyaml/issues/119)) ([eec6f55](https://github.com/jksmth/fyaml/commit/eec6f55c85aec1606dc436376e388512ac7a10eb))

## [Unreleased]

### Changed

* **go-yaml v4.0.0 upgrade** - Upgraded from `v4.0.0-rc.3` to stable `v4.0.0` release
* **V1 output defaults maintain backward compatibility**: Default YAML output style matches go-yaml v3 / v4.0.0-rc.3:
  - Sequence indentation: Full block style (`  - `) by default (v3 compatible)
  - String quoting: Legacy mixed quoting by default (v3 compatible)
  - V4 styles available via `--compact-sequences` and `--quote single|double` flags
  - **Note**: V2 release will switch defaults to go-yaml v4 native styles
* API changes: Updated to use go-yaml v4 API (Load/Dump instead of Unmarshal/Marshal, NewLoader/NewDumper instead of NewDecoder/NewEncoder)
* Error handling: Updated to use go-yaml v4 error types (LoadError/LoadErrors instead of ParserError/TypeError)

### Added

* `--compact-sequences` flag: Opt into compact sequence style (`- `) instead of full block (`  - `)
* `--quote` flag: Control string quoting: `single`, `double`, or `legacy` (default: `legacy` for v3 compatibility)
* `CompactSeqIndent` field in PackOptions API (nil defaults to false for v1 backward compatibility)
* `QuotePreference` field in PackOptions API (empty string defaults to "legacy" for v1 backward compatibility)

### Minor Behavior Changes

* **YAML indent validation**: go-yaml v4 enforces indentation limits. Valid indent values are 2-9 spaces (inclusive). Values outside this range will produce an error. Previous versions had no upper limit.
* **!!merge tag in preserve mode**: The explicit `!!merge` tag is no longer emitted before merge keys (`<<:`) in preserve mode. The merge functionality works identically, but the tag is not output. This is documented go-yaml v4 behavior.
* **Error wording**: Error messages may differ slightly due to go-yaml v4 internal changes, but all errors remain clear and actionable.

## [1.15.4](https://github.com/jksmth/fyaml/compare/v1.15.3...v1.15.4) (2026-01-19)


### Bug Fixes

* improve check message ([#91](https://github.com/jksmth/fyaml/issues/91)) ([dca41d9](https://github.com/jksmth/fyaml/commit/dca41d901ef8c3d7366257c9169630c042881d02))

## [1.15.2](https://github.com/jksmth/fyaml/compare/v1.15.1...v1.15.2) (2026-01-16)


### Bug Fixes

* process includes before anchor collection ([#84](https://github.com/jksmth/fyaml/issues/84)) ([218197e](https://github.com/jksmth/fyaml/commit/218197ee6fbdecfcd9128fe21d917f68da161307))

## [1.15.1](https://github.com/jksmth/fyaml/compare/v1.15.0...v1.15.1) (2026-01-15)


### Bug Fixes

* clarify preserve mode and remove !!str from include-text ([#82](https://github.com/jksmth/fyaml/issues/82)) ([d4d9020](https://github.com/jksmth/fyaml/commit/d4d9020b1183cfde7c9c89ac54467e835c3dcbc4))

## [1.15.0](https://github.com/jksmth/fyaml/compare/v1.14.2...v1.15.0) (2026-01-15)


### Features

* add --chroot flag for shared includes ([#80](https://github.com/jksmth/fyaml/issues/80)) ([31c6ebd](https://github.com/jksmth/fyaml/commit/31c6ebdf6b7cac732f061d5ee60fddaf44292a73))

## [1.14.2](https://github.com/jksmth/fyaml/compare/v1.14.1...v1.14.2) (2026-01-14)


### Bug Fixes

* Add verbose debug logging for invalid YAML validation errors ([#78](https://github.com/jksmth/fyaml/issues/78)) ([6f65d8a](https://github.com/jksmth/fyaml/commit/6f65d8ac4367b969877c7f855da319a73aafde6b))

## [1.14.1](https://github.com/jksmth/fyaml/compare/v1.14.0...v1.14.1) (2026-01-14)


### Bug Fixes

* validate YAML output in preserve mode with anchors ([#76](https://github.com/jksmth/fyaml/issues/76)) ([918adbf](https://github.com/jksmth/fyaml/commit/918adbfe296bb946f591faa89a88c0a7551170dd))

## [1.14.0](https://github.com/jksmth/fyaml/compare/v1.13.1...v1.14.0) (2026-01-13)


### Features

* add cross-file YAML anchor support ([#73](https://github.com/jksmth/fyaml/issues/73)) ([a63d40e](https://github.com/jksmth/fyaml/commit/a63d40e1be0895465fda9efdf5453bddd5c33f55))

## [1.13.1](https://github.com/jksmth/fyaml/compare/v1.13.0...v1.13.1) (2026-01-12)


### Bug Fixes

* resolve nested include paths relative to included file location ([#71](https://github.com/jksmth/fyaml/issues/71)) ([1ee7c58](https://github.com/jksmth/fyaml/commit/1ee7c58b81e9b639daba52b825f179000fca8907))

## [1.13.0](https://github.com/jksmth/fyaml/compare/v1.12.0...v1.13.0) (2026-01-11)


### Features

* add multi-document YAML support and refactor filetree ([#69](https://github.com/jksmth/fyaml/issues/69)) ([0133dc3](https://github.com/jksmth/fyaml/commit/0133dc3862d4f69a1c0c4613fd9451a6b997c751))

## [1.12.0](https://github.com/jksmth/fyaml/compare/v1.11.0...v1.12.0) (2026-01-10)


### Features

* add public API for programmatic usage ([#67](https://github.com/jksmth/fyaml/issues/67)) ([0b2d079](https://github.com/jksmth/fyaml/commit/0b2d079558e787b34fd367e64a6deb7c9dbebec6))

## [1.11.0](https://github.com/jksmth/fyaml/compare/v1.10.0...v1.11.0) (2026-01-09)


### Features

* add stdin support for --check command ([#64](https://github.com/jksmth/fyaml/issues/64)) ([c918a88](https://github.com/jksmth/fyaml/commit/c918a88f8fb8e2e7b0e7fb584b330e0d5d4a4970))

## [1.10.0](https://github.com/jksmth/fyaml/compare/v1.9.1...v1.10.0) (2026-01-09)


### Features

* add shallow and deep merge strategies ([#62](https://github.com/jksmth/fyaml/issues/62)) ([ce94ac6](https://github.com/jksmth/fyaml/commit/ce94ac6fdb43a2f4384dea77490a6c027f718e96))

## [1.9.1](https://github.com/jksmth/fyaml/compare/v1.9.0...v1.9.1) (2026-01-09)


### Bug Fixes

* normalize non-string map keys for canonical mode and JSON output ([#60](https://github.com/jksmth/fyaml/issues/60)) ([75557ad](https://github.com/jksmth/fyaml/commit/75557ad6f4dd493dce4236aa71ce30dc112c19e6))

## [1.9.0](https://github.com/jksmth/fyaml/compare/v1.8.0...v1.9.0) (2026-01-09)


### Features

* **mode:** add preserve mode for comment and key order preservation ([#56](https://github.com/jksmth/fyaml/issues/56)) ([b6ea4af](https://github.com/jksmth/fyaml/commit/b6ea4afa2a43a10d63e76744d6d29565ec422aae))

## [1.8.0](https://github.com/jksmth/fyaml/compare/v1.7.0...v1.8.0) (2026-01-04)


### Features

* move pack to rootCmd and update docs for default directory ([#54](https://github.com/jksmth/fyaml/issues/54)) ([57e1eaa](https://github.com/jksmth/fyaml/commit/57e1eaa0aed20e9df5e20f18ed54d5b065b61def))

## [1.7.0](https://github.com/jksmth/fyaml/compare/v1.6.0...v1.7.0) (2026-01-03)


### Features

* add --indent flag for YAML/JSON output ([4766c2a](https://github.com/jksmth/fyaml/commit/4766c2a9812a35bed1f23c4eb26362258f497315))
* Improve documentation, add indent flag, and fix error handling ([#44](https://github.com/jksmth/fyaml/issues/44)) ([4766c2a](https://github.com/jksmth/fyaml/commit/4766c2a9812a35bed1f23c4eb26362258f497315))


### Bug Fixes

* replace panic with error handling in mergeTree ([4766c2a](https://github.com/jksmth/fyaml/commit/4766c2a9812a35bed1f23c4eb26362258f497315))

## [1.6.0](https://github.com/jksmth/fyaml/compare/v1.5.0...v1.6.0) (2026-01-03)


### Features

* **extensions:** add @ directory support ([#42](https://github.com/jksmth/fyaml/issues/42)) ([b25cc8a](https://github.com/jksmth/fyaml/commit/b25cc8a242019d17ad6837e5bb12f54676bc459e))

## [1.5.0](https://github.com/jksmth/fyaml/compare/v1.4.0...v1.5.0) (2026-01-03)


### Features

* **includes:** add unified tag-based include system ([#39](https://github.com/jksmth/fyaml/issues/39)) ([9e927c2](https://github.com/jksmth/fyaml/commit/9e927c29de15834dfbd1fc2d6f9b9a308e2ea7fa))

## [1.4.0](https://github.com/jksmth/fyaml/compare/v1.3.0...v1.4.0) (2026-01-02)


### Features

* add --convert-booleans flag and improve CLI organization ([#37](https://github.com/jksmth/fyaml/issues/37)) ([c0c14b5](https://github.com/jksmth/fyaml/commit/c0c14b58a508d505e1b31856df5788770c408f30))

## [1.3.0](https://github.com/jksmth/fyaml/compare/v1.2.0...v1.3.0) (2026-01-02)


### Features

* add verbose logging with shared logger package ([#34](https://github.com/jksmth/fyaml/issues/34)) ([8428688](https://github.com/jksmth/fyaml/commit/842868805ebdfef82b7fddc14f70c9f272555d21))

## [1.2.0](https://github.com/jksmth/fyaml/compare/v1.1.0...v1.2.0) (2026-01-01)


### Features

* Include path confinement ([#31](https://github.com/jksmth/fyaml/issues/31)) ([7980b7d](https://github.com/jksmth/fyaml/commit/7980b7d68776d3d0f884b1938679437b27976a83))

## [1.1.0](https://github.com/jksmth/fyaml/compare/v1.0.7...v1.1.0) (2026-01-01)


### Features

* add support for file includes ([#29](https://github.com/jksmth/fyaml/issues/29)) ([674aca0](https://github.com/jksmth/fyaml/commit/674aca08bb61c949333868d2beaab427b4adb310))

## [1.0.7](https://github.com/jksmth/fyaml/compare/v1.0.6...v1.0.7) (2025-12-30)


### Bug Fixes

* update license date ([#24](https://github.com/jksmth/fyaml/issues/24)) ([9a668b4](https://github.com/jksmth/fyaml/commit/9a668b481307b4e9088fa60bd77f939bfc42bff0))

## [1.0.6](https://github.com/jksmth/fyaml/compare/v1.0.5...v1.0.6) (2025-12-30)


### Bug Fixes

* update release workflow to use goreleaser for the GH release ([#21](https://github.com/jksmth/fyaml/issues/21)) ([674e12b](https://github.com/jksmth/fyaml/commit/674e12b173c0eb20c73494ce9489052032db6539))

## [1.0.5](https://github.com/jksmth/fyaml/compare/v1.0.4...v1.0.5) (2025-12-30)


### Bug Fixes

* use config file for release-please ([#18](https://github.com/jksmth/fyaml/issues/18)) ([b35d2fe](https://github.com/jksmth/fyaml/commit/b35d2fe9d053d456f4fdc256668a4661ee16d2aa))
* use default options for release-please ([#19](https://github.com/jksmth/fyaml/issues/19)) ([d1663ee](https://github.com/jksmth/fyaml/commit/d1663ee9d58647ee1612df63c206993d80c41226))

## [1.0.4](https://github.com/jksmth/fyaml/compare/v1.0.3...v1.0.4) (2025-12-30)


### Bug Fixes

* use keep-existing mode for goreleaser release ([#16](https://github.com/jksmth/fyaml/issues/16)) ([ef67007](https://github.com/jksmth/fyaml/commit/ef67007a3f548d8a96980ba3f84ec9de28211bd6))

## [1.0.3](https://github.com/jksmth/fyaml/compare/v1.0.2...v1.0.3) (2025-12-29)


### Bug Fixes

* set ids for sign in goreleaser ([#11](https://github.com/jksmth/fyaml/issues/11)) ([27dfec2](https://github.com/jksmth/fyaml/commit/27dfec2c1b0a992a0e20ba3c6acbb415c481aaab))

## [1.0.2](https://github.com/jksmth/fyaml/compare/v1.0.1...v1.0.2) (2025-12-29)


### Bug Fixes

* use PAT for release-please ([#9](https://github.com/jksmth/fyaml/issues/9)) ([3c0dda8](https://github.com/jksmth/fyaml/commit/3c0dda8e0cd370213bf502a5cb14c30aa9264eae))

## [1.0.1](https://github.com/jksmth/fyaml/compare/v1.0.0...v1.0.1) (2025-12-29)


### Bug Fixes

* add release-please and release automation ([#5](https://github.com/jksmth/fyaml/issues/5)) ([0f9a0a1](https://github.com/jksmth/fyaml/commit/0f9a0a10338325e3aff9435a2d9c2c6c35d74f76))

## [Unreleased]
