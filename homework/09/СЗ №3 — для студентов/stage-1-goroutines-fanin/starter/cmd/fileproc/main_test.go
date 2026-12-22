package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunExplicitPaths(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two\n\nthree")
	missing := filepath.Join(dir, "missing.txt")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-workers=2", path, missing}, dir, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("unexpected exit code: %d", code)
	}

	want := path + ": строк 3, слов 3\n" + "всего файлов 2, строк 3, слов 3, ошибок 1\n"

	if stdout.String() != want {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	if !strings.Contains(stderr.String(), missing) {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunCurrentDir(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two")

	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, nested, "ignored.txt", "ignored")

	var stdout, stderr bytes.Buffer
	code := run(nil, dir, &stdout, &stderr)

	want := path + ": строк 1, слов 2\n" + "всего файлов 1, строк 1, слов 2, ошибок 0\n"

	if code != 0 || stdout.String() != want || stderr.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  string
		code int
	}{
		{"help", "-help", 0},
		{"invalid workers", "-workers=abc", 2},
		{"unknown flag", "-unknown", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run([]string{tc.arg}, t.TempDir(), &stdout, &stderr)

			if code != tc.code || stdout.Len() != 0 || stderr.Len() == 0 {
				t.Fatalf("code=%d stdout=%q stderr=%q",
					code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestRunMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	var stdout, stderr bytes.Buffer
	code := run(nil, dir, &stdout, &stderr)

	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), dir) {
		t.Fatalf("code=%d stdout=%q stderr=%q",
			code, stdout.String(), stderr.String())
	}
}

// имитация ошибки записи
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestRunWriteError(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two")

	for _, tc := range []struct {
		name string
		args []string
		dir  string
	}{
		{"file statistic", []string{path}, dir},
		{"summary", nil, t.TempDir()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := run(tc.args, tc.dir, failingWriter{}, &stderr)

			if code != 1 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
		})
	}
}
