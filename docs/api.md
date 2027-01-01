# API Reference

Complete reference for using fyaml as a Go library.

## Overview

Use the `fyaml` package to compile directory-structured YAML/JSON files into a single document from Go code. The API mirrors the CLI functionality: pass a directory path and options, get back the packed document as bytes. `Unpack` splits a YAML file into a folder tree that `Pack` can render back.

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/jksmth/fyaml/v2"
)

func main() {
    result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
        Dir: "./config",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(string(result))
}
```

## Functions

### `Unpack`

```go
func Unpack(ctx context.Context, opts UnpackOptions) (*UnpackResult, error)
```

Splits a YAML file into a folder tree that `Pack` can render back.

**Parameters:**

- `ctx` - Context for cancellation
- `opts` - UnpackOptions configuring the unpack operation

**Returns:**

- `*UnpackResult` - Splits, kept entries, reorders, pack-back options, and files
- `error` - Error if unpacking fails

Unpack is best effort and always verified. It writes nothing if the pack-back self-check fails. `Dir` must be a new or empty folder. A top-level list or scalar is an error: `cannot unpack FILE: the top level is a list, and fyaml folders need a map at the top` (or `a scalar`). An empty file is an error: `cannot unpack FILE: it is empty`. Invalid YAML, including a map that repeats a key, is `ErrUnpackInvalidYAML`.

### `Pack`

```go
func Pack(ctx context.Context, opts PackOptions) ([]byte, error)
```

Compiles a directory of YAML/JSON files into a single document.

**Parameters:**

- `ctx` - Context for cancellation and timeout support
- `opts` - PackOptions configuring the packing operation

**Returns:**

- `[]byte` - The packed document as bytes
- `error` - Error if packing fails

**Behavior:**

- Safe for concurrent use by multiple goroutines (with separate PackOptions instances)
- Supports context cancellation
- Returns deterministic output based on directory structure
- Applies sensible defaults for all options

**Example:**

```go
result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir:    "./config",
    Format: fyaml.FormatYAML,
    Mode:   fyaml.ModeCanonical,
})
```

### `ParseFormat`

```go
func ParseFormat(s string) (Format, error)
```

Parses a format string and returns the corresponding Format type.

**Parameters:**

- `s` - Format string ("yaml" or "json")

**Returns:**

- `Format` - The parsed format constant
- `error` - Returns `ErrInvalidFormat` if the format is invalid

**Example:**

```go
format, err := fyaml.ParseFormat("json")
if err != nil {
    log.Fatal(err)
}
// format == fyaml.FormatJSON
```

### `ParseMode`

```go
func ParseMode(s string) (Mode, error)
```

Parses a mode string and returns the corresponding Mode type.

**Parameters:**

- `s` - Mode string ("canonical" or "preserve")

**Returns:**

- `Mode` - The parsed mode constant
- `error` - Returns `ErrInvalidMode` if the mode is invalid

**Example:**

```go
mode, err := fyaml.ParseMode("preserve")
if err != nil {
    log.Fatal(err)
}
// mode == fyaml.ModePreserve
```

### `ParseMergeStrategy`

```go
func ParseMergeStrategy(s string) (MergeStrategy, error)
```

Parses a merge strategy string and returns the corresponding MergeStrategy type.

**Parameters:**

- `s` - Strategy string ("shallow" or "deep")

**Returns:**

- `MergeStrategy` - The parsed strategy constant
- `error` - Returns `ErrInvalidMergeStrategy` if the strategy is invalid

**Example:**

```go
strategy, err := fyaml.ParseMergeStrategy("deep")
if err != nil {
    log.Fatal(err)
}
// strategy == fyaml.MergeDeep
```

### `ParseQuote`

```go
func ParseQuote(s string) (Quote, error)
```

Parses a quote style string and returns the corresponding Quote type.

**Parameters:**

- `s` - Quote string (`single`, `double`, or `legacy`). An empty string is rejected.

**Returns:**

- `Quote` - The parsed quote constant
- `error` - Returns `ErrInvalidQuote` if the value is invalid. The error lists the valid values.

**Example:**

```go
quote, err := fyaml.ParseQuote("single")
if err != nil {
    log.Fatal(err)
}
// quote == fyaml.QuoteSingle
```

### `ParseYAMLVersion`

```go
func ParseYAMLVersion(s string) (YAMLVersion, error)
```

Parses a YAML version string and returns the corresponding YAMLVersion type.

**Parameters:**

- `s` - Version string (`auto`, `1.1`, or `1.2`). An empty string is rejected. Read `1.1` as text: a YAML number parser would turn it into a float.

**Returns:**

- `YAMLVersion` - The parsed version constant
- `error` - Returns `ErrInvalidYAMLVersion` if the value is invalid. The error lists the valid values.

**Example:**

```go
version, err := fyaml.ParseYAMLVersion("1.1")
if err != nil {
    log.Fatal(err)
}
// version == fyaml.YAMLVersion11
```

### `ParseAnchorScope`

```go
func ParseAnchorScope(s string) (AnchorScope, error)
```

Parses an anchors scope string and returns the corresponding AnchorScope type.

**Parameters:**

- `s` - Scope string (`document`, `file`, `folder`, or `global`). An empty string is rejected.

**Returns:**

- `AnchorScope` - The parsed scope constant
- `error` - Returns `ErrInvalidAnchors` if the value is invalid. The error quotes the invalid value and lists the valid ones.

**Example:**

```go
scope, err := fyaml.ParseAnchorScope("folder")
if err != nil {
    log.Fatal(err)
}
// scope == fyaml.AnchorsFolder
```

### `Check`

```go
func Check(generated []byte, expected []byte, opts CheckOptions) error
```

Compares generated output with expected content. Returns `ErrCheckMismatch` if contents don't match.

**Parameters:**

- `generated` - The generated output bytes to check
- `expected` - The expected content bytes
- `opts` - Options for comparison behavior. Format defaults to FormatYAML if empty.

**Returns:**

- `error` - Returns `ErrCheckMismatch` if contents don't match, `nil` if they match

**Behavior:**

- Normalizes empty expected content based on opts.Format:
  - JSON format: empty expected is normalized to `"null\n"` (matches empty Pack() output)
  - YAML format: empty expected stays empty (matches empty Pack() output)
- Performs byte-by-byte comparison after normalization (whitespace differences are detected)
- Useful for programmatic validation in tests and CI/CD

**Example:**

```go
generated := []byte("key: value\n")
expected := []byte("key: value\n")

err := fyaml.Check(generated, expected, fyaml.CheckOptions{Format: fyaml.FormatYAML})
if err != nil {
    if errors.Is(err, fyaml.ErrCheckMismatch) {
        // Output doesn't match expected
    }
}
```

### `NewLogger`

```go
func NewLogger(w io.Writer, verbose bool) Logger
```

Creates a logger that writes to the specified io.Writer.

**Parameters:**

- `w` - Writer for log output (typically `os.Stderr`)
- `verbose` - If true, Debugf messages are shown

**Returns:**

- `Logger` - A logger instance

**Example:**

```go
logger := fyaml.NewLogger(os.Stderr, true)

result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir:    "./config",
    Logger: logger,
})
```

### `NopLogger`

```go
func NopLogger() Logger
```

Returns a no-op logger that discards all output.

**Returns:**

- `Logger` - A logger that performs no operations

**Example:**

```go
logger := fyaml.NopLogger()
// Use when you don't need logging but want to be explicit
```

## Types

### `UnpackOptions`

Configures how a YAML file is split into a folder tree.

```go
type UnpackOptions struct {
    File   string   // Required: input .yml or .yaml file
    Dir    string   // Required: destination directory
    Split  []string // Dotted paths to split; empty splits each top-level map one level
    DryRun bool     // Plan, run destination checks, and self-check without writing
    YAMLVersion YAMLVersion // Same type and semantics as PackOptions.YAMLVersion; empty means auto
    Logger Logger   // Optional logger; same type and semantics as PackOptions.Logger
}
```

Unset fields use the documented defaults. `Split` empty means each top-level map is split one level. `DryRun` is off by default. `Dir` must be a new or empty folder. List splitting will be added later.

### `UnpackResult`

```go
type UnpackResult struct {
    Files       []string
    Splits      []UnpackSplit
    Kept        []UnpackKept
    Reordered   []string
    PackBack    UnpackPackBack
    EmptyRoot   bool
}

func (r *UnpackResult) Tree() string
func (r *UnpackResult) Summary() string

type UnpackSplit struct {
    Path  string
    Files []string
    Kind  UnpackSplitKind // UnpackSplitMap today; list splits add another kind later
}

type UnpackKept struct {
    Path    string
    Reason  UnpackReason
    Message string
}

type UnpackPackBack struct {
    Options PackOptions // pass straight to Pack
    Flags   []string    // equivalent fyaml pack CLI flags
}
```

`Files` and `UnpackSplit.Files` are relative to `Dir` and use forward slashes on every OS. A folder path in `UnpackSplit.Files` ends with `/`. `Splits` name each split map, the files or folders written, and `Kind`. `Kept` lists every key left in a parent `@` file, at the root and at every opened nested level. `Kept.Path` is `--split` syntax when the key is a selectable scalar, so a key with a dot or bracket is quoted, for example `config["app.yaml"]`. Otherwise the path is display-only: an alias key, a key that is not a scalar, or a key that contains both kinds of quote. `Reordered` lists the maps whose keys will pack in file name order. In `Splits` and `Reordered`, the top-level map has an empty path. `PackBack.Options` can be passed to `Pack`. Future list splitting may set more `PackOptions` fields. Slice fields are never nil; an unused list is an empty slice. `EmptyRoot` is true when the input was an empty map and Unpack wrote a single `@` file.

The struct fields are the stable contract. `Tree()` and `Summary()` are presentation helpers computed from those fields. Their exact wording may change between releases. `Summary()` prints `kept PATH: reason` for a surprising stay. Expected stays such as `not-selected`, `scalar`, `list`, `alias`, `no-map-children`, and `not-extracted` stay in `Kept` and in debug logging.

`UnpackReason` values are stable machine codes:

- `not-selected` - the entry was outside the `--split` paths
- `scalar`, `list`, `alias` - the value is not a map
- `no-map-children` - a map with no map children, so a folder would hold only its `@` file
- `not-extracted` - a map stayed whole in its parent `@` file because none of its children could be split
- `empty-map` - an empty map that a packed file or folder cannot hold
- `non-string-key` - the key is not a string, and a file or folder name packs as one
- `unsafe-name` - the key is empty or cannot be a file or folder name
- `name-collision` - a sibling would use the same file or folder name, for example because it differs only in case or is the same name after Unicode normalisation
- `comment` - a comment on the key or value, or inside it, would be lost in a file or folder
- `anchor` - an anchor on the value that a file or folder would drop
- `alias-order` - a file or folder would pack an alias before the anchor it uses
- `key-style` - quoting, a file-name quote, or a key tag that pack would change
- `value-style` - flow style or an explicit tag on the value

The human wording is in `UnpackKept.Message`. New reasons may be added in minor releases, for example when list splitting arrives. Callers should handle unknown values.

List splitting will add another `UnpackSplitKind` and `@` files with a numeric order prefix. The result type stays the same.

`UnpackOptions.Logger` has the same type and semantics as `PackOptions.Logger`: optional, nil means no logging, and a nil logger is replaced with a no-op logger.

### `PackOptions`

Configures how a directory is packed into a single document.

```go
type PackOptions struct {
    Dir                    string        // Required: directory to pack
    Format                 Format        // Output format (default: FormatYAML)
    Mode                   Mode          // Output mode (default: ModeCanonical)
    Merge                  MergeStrategy // Merge strategy (default: MergeShallow)
    Includes               Includes      // Process include directives (default: IncludesOn)
    Anchors                AnchorScope   // document, file, folder, or global (default: global)
    FollowExternalSymlinks bool          // Pack file symlinks that resolve outside the pack directory
    YAMLVersion            YAMLVersion   // auto, 1.1, or 1.2 (default: auto)
    NormalizeValues        bool          // Rewrite canonical YAML values from their resolved form
    Chroot                 string        // Security boundary for includes (default: Dir)
    Indent                 int           // Indentation spaces (default: 2)
    IndentLists            IndentLists   // Block sequence indentation (default: IndentListsOff)
    Quote                  Quote         // String quoting preference (default: QuoteSingle)
    LineWidth              int           // YAML wrap width; 0 (default) or negative means no wrapping
    Logger                 Logger        // Optional logger (default: no-op)
}
```

**Fields:**

- **Dir** (required) - The directory to pack. Must be a valid path to an existing directory.
- **Format** - Output format. Defaults to `FormatYAML` if empty.
- **Mode** - Output mode. Defaults to `ModeCanonical` if empty.
- **Merge** - Merge strategy. Defaults to `MergeShallow` if empty. The type is `MergeStrategy`.
- **Includes** - Whether `!include`, `!include-text`, and `<<include()>>` directives are processed. Defaults to `IncludesOn` if empty. Each `<<include(path)>>` in a scalar is replaced in place, including when other text surrounds it and when one value holds several. With `IncludesOff`, those forms stay in the document and a warning is logged for each `!include` tag, `!include-text` tag, and scalar that contains one or more `<<include()>>` directives. A nil `Logger` drops the warning. Matches the `--includes` CLI flag.
- **Anchors** - How far anchors are shared. Empty means `AnchorsGlobal`. Lookup is local-first: the alias's document, then other documents of the same file, then the file's folder and parent folders, then the rest of the tree. The first level that has the name wins. Two definitions at that level return an error that names the alias and every candidate. `AnchorsDocument` keeps YAML's own rule. `AnchorsFile` shares documents of one file. `AnchorsFolder` stops after the parent folders. Unknown values return `ErrInvalidAnchors`. Matches the `--anchors` CLI flag.
- **FollowExternalSymlinks** - If true, file symlinks whose targets resolve outside the pack directory are packed. The default (`false`) fails the pack for those links. Directory symlinks are never followed. Dangling file symlinks always fail the pack. This applies to files in the tree only; `!include`, `!include-text`, and `<<include()>>` are unchanged. Matches the `--follow-external-symlinks` CLI flag.
- **YAMLVersion** - How files are read. Empty means `YAMLVersionAuto`. `YAMLVersionAuto` applies YAML 1.1 booleans only to a document that declares `%YAML 1.1`. `YAMLVersion11` reads every document as YAML 1.1, including mapping keys. A mapping key read as a YAML 1.1 boolean logs a warning with the file and line. `YAMLVersion12` ignores headers. Unknown values return `ErrInvalidYAMLVersion`. Canonical YAML writes a boolean that was read as YAML 1.1 as `true`/`false`. JSON writes a real boolean. Matches the `--yaml-version` CLI flag.
- **NormalizeValues** - If true, canonical YAML rewrites scalars from their resolved value, for example `0755` as `493`. A float keeps a float spelling, so `1.0` stays `1.0`. The default (`false`) keeps values as written. JSON output always converts values to JSON types. JSON keys stay as written unless this field is true, in which case they use the canonical YAML spelling. `NormalizeValues` with `ModePreserve` returns `ErrNormalizeValuesPreserve`. Matches the `--normalize-values` CLI flag.
- **Chroot** - Security/confinement boundary for includes. If empty, defaults to Dir (current behavior). If set, allows includes from outside Dir but within Chroot. Does NOT affect what gets packed - that's still controlled by Dir. A path with a leading `/` in `!include`, `!include-text`, or `<<include()>>` resolves from the chroot root. Any other path remains relative to the file containing the include.
- **Indent** - Number of spaces for indentation. Defaults to 2 if zero. For YAML, fyaml rejects values outside 2-9 with `ErrInvalidIndent`. For JSON, any value of 1 or more is accepted.
- **IndentLists** - Controls block sequence indentation in YAML output. Empty means `IndentListsOff`: compact sequences aligned with the key. `IndentListsOn` indents sequences under the key. Unknown values return `ErrInvalidIndentLists`. Only affects YAML output. Matches the `--indent-lists` CLI flag.
- **Quote** - Style of the quotes that fyaml adds to strings in YAML output. Empty means `QuoteSingle`. `QuoteDouble` prefers double quotes. `QuoteLegacy` uses mixed quoting. Quotes in the input are kept as written, unless `NormalizeValues` is true. Unknown values return `ErrInvalidQuote`. Only affects YAML output.
- **LineWidth** - Preferred column width for wrapping long plain scalars in YAML output. `0` (the default) and any negative value disable wrapping. A positive value is passed to go-yaml as `WithLineWidth`. JSON output ignores this field, the same way `Quote` and `IndentLists` only affect YAML. Matches the `--line-width` CLI flag, which also defaults to `0`.
- **Logger** - Optional logger for warnings and verbose output. If nil, no logging is performed. fyaml writes nothing to stderr itself, so to collect warnings, pass a `Logger` whose `Warnf` keeps them.

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:             "./config",
    Format:          fyaml.FormatJSON,
    Mode:            fyaml.ModePreserve,
    Merge:           fyaml.MergeDeep,
    Anchors:         fyaml.AnchorsGlobal,
    YAMLVersion:     fyaml.YAMLVersion11,
    Chroot:          ".", // Allow includes from project root
    Indent:          4,
    Logger:          fyaml.NewLogger(os.Stderr, true),
}
```

### `Format`

Specifies the output format for the packed document.

```go
type Format string
```

**Constants:**

- `FormatYAML` - YAML format output (default)
- `FormatJSON` - JSON format output. Custom tags such as `!Ref` are dropped with a warning for each (see [Custom Tags](usage/output-format.md#custom-tags)). `!!binary` values are JSON strings of their original base64 text (see [Binary Data](usage/output-format.md#binary-data))

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:    "./config",
    Format: fyaml.FormatJSON,
}
```

### `Mode`

Controls the output behavior of the packed document.

```go
type Mode string
```

**Constants:**

- `ModeCanonical` - Produces canonical output with sorted keys and no comments (default). Values keep the text and quotes they were written with, unless `NormalizeValues` is true. Custom tags are kept
- `ModePreserve` - Preserves authored key order and comments

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:  "./config",
    Mode: fyaml.ModePreserve,
}
```

### `MergeStrategy`

Controls how maps are merged when multiple files contribute to the same key.

```go
type MergeStrategy string
```

**Constants:**

- `MergeShallow` - Uses "last wins" behavior - later values completely replace earlier ones (default)
- `MergeDeep` - Recursively merges nested maps, only replacing values at the leaf level

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:           "./config",
    Merge: fyaml.MergeDeep,
}
```

### `Quote`

Controls string quoting in YAML output.

```go
type Quote string
```

**Constants:**

- `QuoteSingle` - Prefer single quotes (default)
- `QuoteDouble` - Prefer double quotes
- `QuoteLegacy` - Mixed quoting

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:   "./config",
    Quote: fyaml.QuoteLegacy,
}
```

### `IndentLists`

Controls whether block sequences are indented under their key.

```go
type IndentLists string
```

**Constants:**

- `IndentListsOff` - Compact sequences aligned with the key (default)
- `IndentListsOn` - Indent sequences under the key

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:         "./config",
    IndentLists: fyaml.IndentListsOn,
}
```

### `YAMLVersion`

Selects how files are read.

```go
type YAMLVersion string
```

**Constants:**

- `YAMLVersionAuto` - Honour a document's `%YAML 1.1` directive and read every other document as YAML 1.2 (default)
- `YAMLVersion11` - Read every document as YAML 1.1
- `YAMLVersion12` - Read every document as YAML 1.2 and ignore `%YAML` headers

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:         "./config",
    YAMLVersion: fyaml.YAMLVersion11,
}
```

### `Includes`

Controls whether `!include`, `!include-text`, and `<<include()>>` directives are processed.

```go
type Includes string
```

**Constants:**

- `IncludesOn` - Processes the directives (default)
- `IncludesOff` - Leaves the directives in the document and logs a warning for each

**Example:**

```go
opts := fyaml.PackOptions{
    Dir:      "./config",
    Includes: fyaml.IncludesOff,
}
```

### `Logger`

Defines the logging interface for fyaml.

```go
type Logger interface {
    Debugf(format string, args ...interface{})
    Warnf(format string, args ...interface{})
}
```

**Methods:**

- **Debugf** - Logs verbose/debug information (shown when verbose enabled)
- **Warnf** - Logs warnings (always shown)

**Implementation:**

The package provides two implementations:

- `NewLogger()` - Creates a logger that writes to an io.Writer
- `NopLogger()` - Returns a no-op logger that discards all output

**Example:**

```go
type CustomLogger struct{}

func (l *CustomLogger) Debugf(format string, args ...interface{}) {
    // Custom debug logging
}

func (l *CustomLogger) Warnf(format string, args ...interface{}) {
    // Custom warning logging
}

logger := &CustomLogger{}
```

### `CheckOptions`

Configures how `Check` compares content.

```go
type CheckOptions struct {
    Format Format  // Format used for normalization (defaults to FormatYAML if empty)
    // Future options can be added here without breaking changes.
}
```

**Fields:**

- **Format** - Format used for normalization of empty expected content. Defaults to `FormatYAML` if empty.

**Future Extensibility:**

The struct is designed to allow adding options in the future without breaking changes. For example, options like `IgnoreWhitespace bool` could be added later.

**Example:**

```go
// With explicit format
err := fyaml.Check(generated, expected, fyaml.CheckOptions{
    Format: fyaml.FormatYAML,
})

// Default format (YAML)
err := fyaml.Check(generated, expected, fyaml.CheckOptions{})

// Future usage (when options are added):
// err := fyaml.Check(generated, expected, fyaml.CheckOptions{
//     Format:           fyaml.FormatYAML,
//     IgnoreWhitespace: true,
// })
```

## Errors

fyaml defines sentinel errors for programmatic error handling. Use `errors.Is()` to check for specific errors.

### Error Types

```go
var (
    ErrDirectoryRequired    = errors.New("directory is required")
    ErrInvalidFormat        = errors.New("invalid format")
    ErrInvalidMode          = errors.New("invalid mode")
    ErrInvalidMergeStrategy = errors.New("invalid merge strategy")
    ErrInvalidIncludes      = errors.New("invalid includes setting")
    ErrInvalidQuote         = errors.New("invalid quote")
    ErrInvalidIndentLists   = errors.New("invalid indent-lists setting")
    ErrInvalidYAMLVersion   = errors.New("invalid YAML version")
    ErrInvalidAnchors       = errors.New("invalid anchors")
    ErrNormalizeValuesPreserve = errors.New("normalize-values cannot be used with preserve mode")
    ErrInvalidIndent        = errors.New("invalid indent")
    ErrCheckMismatch        = errors.New("output mismatch")
    ErrFileRequired           = errors.New("file is required")
    ErrDestinationNotEmpty    = errors.New("destination is not empty")
    ErrDestinationSymlink     = errors.New("destination is a symlink")
    ErrDestinationNotDir      = errors.New("destination is not a directory")
    ErrUnpackInvalidYAML      = errors.New("invalid YAML input")
    ErrUnpackUnsupportedInput = errors.New("unsupported unpack input")
    ErrInvalidSplitPath       = errors.New("invalid split path")
    ErrSplitPathUnmatched     = errors.New("split path matched no key")
    ErrUnpackSelfCheck        = errors.New("unpack self-check failed")
)
```

### Error Handling

```go
result, err := fyaml.Pack(ctx, opts)
if err != nil {
    if errors.Is(err, fyaml.ErrDirectoryRequired) {
        // Handle missing directory
    } else if errors.Is(err, fyaml.ErrInvalidFormat) {
        // Handle invalid format
    } else if errors.Is(err, fyaml.ErrInvalidMode) {
        // Handle invalid mode
    } else if errors.Is(err, fyaml.ErrInvalidMergeStrategy) {
        // Handle invalid merge strategy
    } else if errors.Is(err, fyaml.ErrInvalidIncludes) {
        // Handle invalid includes setting
    } else if errors.Is(err, fyaml.ErrInvalidQuote) {
        // Handle invalid quote
    } else if errors.Is(err, fyaml.ErrInvalidIndent) {
        // Handle invalid indent
    } else {
        // Handle other errors (I/O, parsing, etc.)
    }
}

err = fyaml.Check(generated, expected, fyaml.CheckOptions{Format: fyaml.FormatYAML})
if err != nil {
    if errors.Is(err, fyaml.ErrCheckMismatch) {
        // Handle output mismatch
    }
}
```

### Error Details

- **ErrDirectoryRequired** - Returned when `Dir` is empty or not provided
- **ErrInvalidFormat** - Returned when `Format` is not `FormatYAML` or `FormatJSON`
- **ErrInvalidMode** - Returned when `Mode` is not `ModeCanonical` or `ModePreserve`
- **ErrInvalidMergeStrategy** - Returned when `MergeStrategy` is not `MergeShallow` or `MergeDeep`
- **ErrInvalidIncludes** - Returned when `Includes` is not `IncludesOn` or `IncludesOff`
- **ErrInvalidQuote** - Returned when `Quote` is not `QuoteSingle`, `QuoteDouble`, or `QuoteLegacy`
- **ErrInvalidIndentLists** - Returned when `IndentLists` is not `IndentListsOn` or `IndentListsOff`
- **ErrInvalidYAMLVersion** - Returned when `YAMLVersion` is not `auto`, `1.1`, or `1.2`
- **ErrInvalidAnchors** - Returned when `Anchors` is not `document`, `folder`, or `global`
- **ErrNormalizeValuesPreserve** - Returned when `NormalizeValues` is true and `Mode` is `ModePreserve`
- **ErrInvalidIndent** - Returned when `Indent` is outside the allowed range (YAML 2-9, JSON 1 and above)
- **ErrCheckMismatch** - Returned when `Check()` finds differences between generated and expected content
- **ErrFileRequired** - Returned when unpack `File` is empty
- **ErrDestinationNotEmpty** - Returned when the unpack destination exists and is not empty
- **ErrDestinationSymlink** - Returned when the unpack destination is a symlink
- **ErrDestinationNotDir** - Returned when the unpack destination exists and is not a directory
- **ErrUnpackInvalidYAML** - Returned when unpack input is not valid YAML, including a map that repeats a key
- **ErrUnpackUnsupportedInput** - Returned when unpack input is empty, JSON, multi-document, or its top level is a list or scalar
- **ErrInvalidSplitPath** - Returned when a `--split` path is malformed, or uses a list form such as `groups[name]`, which is not supported yet
- **ErrSplitPathUnmatched** - Returned when a `--split` path matches no key
- **ErrUnpackSelfCheck** - Returned when packing the planned tree does not match packing the input, in preserve or canonical mode

## Examples

### Basic Usage

```go
result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir: "./config",
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(result))
```

### With All Options

```go
result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir:             "./config",
    Format:          fyaml.FormatJSON,
    Mode:            fyaml.ModePreserve,
    Merge:           fyaml.MergeDeep,
    Anchors:         fyaml.AnchorsGlobal,
    YAMLVersion:     fyaml.YAMLVersion11,
    Indent:          4,
    Logger:          fyaml.NewLogger(os.Stderr, true),
})
```

### With Context Timeout

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

result, err := fyaml.Pack(ctx, fyaml.PackOptions{
    Dir: "./config",
})
```

### With Error Handling

```go
result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir: "./config",
})
if err != nil {
    if errors.Is(err, fyaml.ErrDirectoryRequired) {
        log.Fatal("Directory is required")
    } else if errors.Is(err, fyaml.ErrInvalidFormat) {
        log.Fatal("Invalid format specified")
    }
    log.Fatalf("Pack failed: %v", err)
}
```

### With Logging

```go
logger := fyaml.NewLogger(os.Stderr, true)

result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir:    "./config",
    Logger: logger,
})
```

### Parsing User Input

```go
formatStr := "json"
format, err := fyaml.ParseFormat(formatStr)
if err != nil {
    return fmt.Errorf("invalid format %q: %w", formatStr, err)
}

modeStr := "preserve"
mode, err := fyaml.ParseMode(modeStr)
if err != nil {
    return fmt.Errorf("invalid mode %q: %w", modeStr, err)
}

result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir:    "./config",
    Format: format,
    Mode:   mode,
})
```

### Validating Output

```go
// Pack and validate against expected output
result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
    Dir: "./config",
})
if err != nil {
    log.Fatal(err)
}

expected, err := os.ReadFile("expected.yml")
if err != nil {
    log.Fatal(err)
}

err = fyaml.Check(result, expected, fyaml.CheckOptions{Format: fyaml.FormatYAML})
if err != nil {
    if errors.Is(err, fyaml.ErrCheckMismatch) {
        log.Fatal("Generated output doesn't match expected")
    }
    log.Fatal(err)
}
```

## Concurrency

`Pack()` is safe for concurrent use by multiple goroutines, provided that:

- Each call uses a separate `PackOptions` instance
- If multiple goroutines share the same `Logger` instance, log output may interleave (this does not affect correctness, only log formatting)

**Example:**

```go
var wg sync.WaitGroup
for _, dir := range []string{"./config1", "./config2", "./config3"} {
    wg.Add(1)
    go func(d string) {
        defer wg.Done()
        result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
            Dir: d,
        })
        // Handle result...
    }(dir)
}
wg.Wait()
```

## Context Support

The `Pack()` function accepts a `context.Context` for cancellation and timeout support.

**Cancellation:**

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

// Cancel after some condition
go func() {
    time.Sleep(5 * time.Second)
    cancel()
}()

result, err := fyaml.Pack(ctx, opts)
if err != nil {
    if errors.Is(err, context.Canceled) {
        // Operation was canceled
    }
}
```

**Timeout:**

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

result, err := fyaml.Pack(ctx, opts)
if err != nil {
    if errors.Is(err, context.DeadlineExceeded) {
        // Operation timed out
    }
}
```

## Defaults

When options are not specified, `Pack()` applies sensible defaults:

- **Format** - `FormatYAML`
- **Mode** - `ModeCanonical`
- **Merge** - `MergeShallow`
- **Quote** - `QuoteSingle`
- **IndentLists** - `IndentListsOff`
- **Includes** - `IncludesOn`
- **NormalizeValues** - `false`
- **Indent** - `2`
- **LineWidth** - `0` (no wrapping; a negative value also disables wrapping)
- **Logger** - No-op logger (no output)

**Example:**

```go
// All of these are equivalent:
opts1 := fyaml.PackOptions{Dir: "./config"}
opts2 := fyaml.PackOptions{
    Dir:           "./config",
    Format:        fyaml.FormatYAML,
    Mode:          fyaml.ModeCanonical,
    Merge:         fyaml.MergeShallow,
    Includes:      fyaml.IncludesOn,
    Indent:        2,
    IndentLists:   fyaml.IndentListsOff,
    Quote:         fyaml.QuoteSingle,
}
```

## See Also

- [pkg.go.dev](https://pkg.go.dev/github.com/jksmth/fyaml/v2) - Complete godoc documentation
- [Usage Guide](usage/index.md) - How fyaml works and common patterns
- [Examples](examples.md) - Detailed examples with outputs
- [Command Reference](reference.md) - CLI command and flag reference
