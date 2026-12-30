package yamldirective

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2/internal/logger"
	"go.yaml.in/yaml/v4"
)

func TestAccept_RewritesAndRetries(t *testing.T) {
	var log bytes.Buffer
	var calls int
	err := Accept([]byte("%YAML 1.2\r\n---\r\nname: svc\r\n"), "svc.yml", logger.New(&log, true), func(b []byte) error {
		calls++
		if calls == 1 {
			return &yaml.LoadError{Message: incompatibleMsg, Mark: yaml.Mark{Line: 1, Column: 1}}
		}
		if !bytes.HasPrefix(b, []byte("\r\n---\r\n")) {
			t.Fatalf("retry = %q", b)
		}
		var v map[string]string
		return yaml.Unmarshal(b, &v)
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
	if !strings.Contains(log.String(), "[DEBUG] svc.yml declares %YAML 1.2; parsing as YAML 1.2") || strings.Contains(log.String(), "[WARN]") {
		t.Fatalf("log = %s", log.String())
	}
}

func TestAccept_RealParser(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr string
	}{
		{name: "1.2", in: "%YAML 1.2\n---\nname: svc\n"},
		{name: "1.3", in: "%YAML 1.3\n---\nname: svc\n"},
		{name: "1.0", in: "%YAML 1.0\n---\na: 1\n"},
		{name: "2.0", in: "%YAML 2.0\n---\nname: svc\n", wantErr: "incompatible YAML document"},
		{name: "2.0 no newline", in: "%YAML 2.0", wantErr: "incompatible YAML document"},
		{name: "1.1", in: "%YAML 1.1\n---\nname: svc\n"},
		{name: "bom", in: "\uFEFF%YAML 1.2\n---\nname: svc\n"},
		{name: "comment", in: "%YAML 1.2 # kept\n---\nname: svc\n"},
		{name: "two docs", in: "%YAML 1.2\n---\na: 1\n...\n%YAML 1.3\n---\nb: 2\n"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := Accept([]byte(tt.in), "svc.yml", nil, func(b []byte) error {
				loader, lerr := yaml.NewLoader(bytes.NewReader(b))
				if lerr != nil {
					return lerr
				}
				var doc yaml.Node
				for {
					if lerr = loader.Load(&doc); lerr != nil {
						if lerr == io.EOF {
							return nil
						}
						return lerr
					}
				}
			})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestAccept_LeavesOtherErrors(t *testing.T) {
	orig := &yaml.LoadError{Message: incompatibleMsg, Mark: yaml.Mark{Line: 1, Column: 1}}
	err := Accept([]byte("name: svc\n"), "svc.yml", nil, func([]byte) error { return orig })
	if err != orig {
		t.Fatalf("error = %v", err)
	}

	plain := errors.New("found incompatible YAML document")
	err = Accept([]byte("%YAML 1.2\n---\na: 1\n"), "svc.yml", nil, func([]byte) error { return plain })
	if err != plain {
		t.Fatalf("untyped error = %v", err)
	}

	outOfRange := &yaml.LoadError{Message: incompatibleMsg, Mark: yaml.Mark{Line: 9, Column: 1}}
	err = Accept([]byte("%YAML 1.2\n"), "svc.yml", nil, func([]byte) error { return outOfRange })
	if err != outOfRange {
		t.Fatalf("out of range = %v", err)
	}
}

func TestAccept_LoadErrors(t *testing.T) {
	err := Accept([]byte("name: svc\n%YAML 1.3\n"), "svc.yml", logger.Nop(), func(b []byte) error {
		if bytes.Contains(b, []byte("%YAML")) {
			return &yaml.LoadErrors{Errors: []*yaml.LoadError{
				{Message: "other", Mark: yaml.Mark{Line: 1, Column: 1}},
				{Message: incompatibleMsg, Mark: yaml.Mark{Line: 2, Column: 1}},
			}}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
