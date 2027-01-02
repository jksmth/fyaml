package fyaml_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jksmth/fyaml/v2"
)

func TestCheck_MismatchErrorUnwrapAndDiff(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir}
	expected := []byte("key: different\n")

	err := fyaml.Check(context.Background(), opts, expected)
	if err == nil {
		t.Fatal("Check() with mismatched content should return error")
	}
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Fatalf("Check() should match ErrCheckMismatch, got: %v", err)
	}

	var mm *fyaml.CheckMismatchError
	if !errors.As(err, &mm) {
		t.Fatalf("Check() should return *CheckMismatchError, got: %T", err)
	}
	if mm.Unwrap() != fyaml.ErrCheckMismatch {
		t.Errorf("Unwrap() = %v, want ErrCheckMismatch", mm.Unwrap())
	}
	if mm.Error() != fyaml.ErrCheckMismatch.Error() {
		t.Errorf("Error() = %q, want %q", mm.Error(), fyaml.ErrCheckMismatch.Error())
	}
	for _, want := range []string{
		"--- expected\n",
		"+++ packed\n",
		"-key: different\n",
		"+key: value\n",
	} {
		if !strings.Contains(mm.Diff, want) {
			t.Errorf("Diff missing %q:\n%s", want, mm.Diff)
		}
	}
}

func TestCheck_PackErrorUnchanged(t *testing.T) {
	err := fyaml.Check(context.Background(), fyaml.PackOptions{}, []byte("key: value\n"))
	if !errors.Is(err, fyaml.ErrDirectoryRequired) {
		t.Errorf("Check() pack failure = %v, want ErrDirectoryRequired", err)
	}
	if errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("Check() pack failure should not match ErrCheckMismatch, got: %v", err)
	}
}

func TestCheck_CRLFIsMismatch(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir}
	packed, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	crlf := []byte(strings.ReplaceAll(string(packed), "\n", "\r\n"))

	err = fyaml.Check(context.Background(), opts, crlf)
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("Check() with CRLF expected should mismatch, got: %v", err)
	}
}

func TestCheck_MissingFinalNewlineIsMismatch(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	opts := fyaml.PackOptions{Dir: dir}
	packed, err := fyaml.Pack(context.Background(), opts)
	if err != nil {
		t.Fatalf("Pack() error = %v", err)
	}
	if len(packed) == 0 || packed[len(packed)-1] != '\n' {
		t.Fatalf("Pack() should write a final newline, got %q", packed)
	}

	err = fyaml.Check(context.Background(), opts, packed[:len(packed)-1])
	if !errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("Check() with missing final newline should mismatch, got: %v", err)
	}
	var mm *fyaml.CheckMismatchError
	if !errors.As(err, &mm) {
		t.Fatalf("Check() should return *CheckMismatchError, got: %T", err)
	}
	if !strings.Contains(mm.Diff, "\\ No newline at end of file\n") {
		t.Errorf("Diff should mark the missing final newline:\n%s", mm.Diff)
	}
}

func TestCheck_CanceledContext(t *testing.T) {
	dir := createTestDir(t, map[string]string{
		"key.yml": "key: value\n",
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := fyaml.Check(ctx, fyaml.PackOptions{Dir: dir}, []byte("key: value\n"))
	if err == nil {
		t.Fatal("Check() with canceled context should return error")
	}
	if errors.Is(err, fyaml.ErrCheckMismatch) {
		t.Errorf("canceled Check() should not match ErrCheckMismatch, got: %v", err)
	}
}
