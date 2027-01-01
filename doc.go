// Package fyaml compiles a folder tree of YAML/JSON files into a single document.
//
// Use fyaml to organize large configuration files (CircleCI config, GitHub Actions,
// Prometheus/Grafana rules, Kubernetes manifests) as a directory structure, then
// compile them into the single YAML file your tools expect.
//
// Directory names become map keys, file names (without extension) become nested keys,
// and files starting with @ merge their contents into the parent directory.
//
// Output is deterministic: canonical mode (default) sorts keys and removes comments,
// while preserve mode maintains authored order and comments.
//
// Unpack splits a YAML file into a folder tree that Pack can render back.
//
// Example:
//
//	package main
//
//	import (
//		"context"
//		"fmt"
//		"log"
//
//		"github.com/jksmth/fyaml/v2"
//	)
//
//	func main() {
//		result, err := fyaml.Pack(context.Background(), fyaml.PackOptions{
//			Dir: "./config",
//		})
//		if err != nil {
//			log.Fatal(err)
//		}
//		fmt.Println(string(result))
//	}
//
// Error Handling:
//
// The package defines sentinel errors for programmatic error handling:
//   - ErrDirectoryRequired
//   - ErrInvalidFormat
//   - ErrInvalidMode
//   - ErrInvalidMergeStrategy
//   - ErrInvalidIncludes
//   - ErrInvalidQuote
//   - ErrInvalidIndentLists
//   - ErrInvalidYAMLVersion
//   - ErrInvalidAnchors
//   - ErrInvalidIndent
//   - ErrCheckMismatch
//   - ErrFileRequired
//   - ErrDestinationNotEmpty
//   - ErrDestinationSymlink
//   - ErrDestinationNotDir
//   - ErrUnpackInvalidYAML
//   - ErrUnpackUnsupportedInput
//   - ErrInvalidSplitPath
//   - ErrSplitPathUnmatched
//   - ErrUnpackSelfCheck
//
// Use errors.Is() to check for specific errors:
//
//	result, err := fyaml.Pack(ctx, opts)
//	if err != nil {
//		if errors.Is(err, fyaml.ErrInvalidFormat) {
//			// Handle invalid format
//		}
//	}
//
//	err := fyaml.Check(generated, expected, fyaml.CheckOptions{Format: fyaml.FormatYAML})
//	if err != nil {
//		if errors.Is(err, fyaml.ErrCheckMismatch) {
//			// Handle output mismatch
//		}
//	}
//
// For more examples, see the examples in the test files.
package fyaml
