// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package diff

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clean(text []byte) []byte {
	text = bytes.ReplaceAll(text, []byte("$\n"), []byte("\n"))
	text = bytes.TrimSuffix(text, []byte("^D\n"))
	return text
}

func Test(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.txt")
	if len(files) == 0 {
		t.Fatalf("no testdata")
	}

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			a, err := parseTxtarFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if len(a) != 3 || a[2].name != "diff" {
				t.Fatalf("%s: want three files, third named \"diff\"", file)
			}
			diffs := Diff(a[0].name, clean(a[0].data), a[1].name, clean(a[1].data))
			want := clean(a[2].data)
			if !bytes.Equal(diffs, want) {
				t.Fatalf("%s: have:\n%s\nwant:\n%s\n%s", file,
					diffs, want, Diff("have", diffs, "want", want))
			}
		})
	}
}

// parseTxtarFile is a minimal stand-in for internal/txtar.ParseFile, which
// this module cannot import. It understands the txtar subset used by testdata.
type txtarFile struct {
	name string
	data []byte
}

func parseTxtarFile(file string) ([]txtarFile, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parseTxtar(data), nil
}

func parseTxtar(data []byte) []txtarFile {
	var files []txtarFile
	_, name, rest := findTxtarMarker(data)
	for name != "" {
		f := txtarFile{name: name}
		f.data, name, rest = findTxtarMarker(rest)
		files = append(files, f)
	}
	return files
}

func findTxtarMarker(data []byte) (before []byte, name string, after []byte) {
	i := 0
	for {
		if name, after = txtarMarker(data[i:]); name != "" {
			return data[:i], name, after
		}
		j := bytes.Index(data[i:], []byte("\n-- "))
		if j < 0 {
			return fixTxtarNL(data), "", nil
		}
		i += j + 1
	}
}

func txtarMarker(data []byte) (name string, after []byte) {
	if !bytes.HasPrefix(data, []byte("-- ")) {
		return "", nil
	}
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		data, after = data[:i], data[i+1:]
	}
	if !bytes.HasSuffix(data, []byte(" --")) || len(data) < len("-- ")+len(" --") {
		return "", nil
	}
	return strings.TrimSpace(string(data[len("-- ") : len(data)-len(" --")])), after
}

func fixTxtarNL(data []byte) []byte {
	if len(data) == 0 || data[len(data)-1] == '\n' {
		return data
	}
	d := make([]byte, len(data)+1)
	copy(d, data)
	d[len(data)] = '\n'
	return d
}
