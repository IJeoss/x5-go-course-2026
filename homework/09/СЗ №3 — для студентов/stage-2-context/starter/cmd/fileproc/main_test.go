package main

import (
	"bytes"
	"context"
	"fmt"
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

func checkOutput(t *testing.T, got, want string) {
	t.Helper()

	rest, ok := strings.CutPrefix(got, want)
	if !ok {
		t.Fatalf("unexpected stdout: %q", got)
	}

	var before, after int
	n, err := fmt.Sscanf(rest, "горутин до %d, после %d\n", &before, &after)

	if err != nil || n != 2 || before < 1 || after < 1 {
		t.Fatalf("unexpected goroutine statistics: %q", rest)
	}
}

func TestRunExplicitPaths(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two\n\nthree")
	missing := filepath.Join(dir, "missing.txt")

	var stdout, stderr bytes.Buffer
	code := run(
		[]string{"-timeout=3s", "-workers=2", path, missing},
		dir, &stdout, &stderr,
	)

	if code != 1 || !strings.Contains(stderr.String(), missing) {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	want := path + ": строк 3, слов 3\n" +
		"всего файлов 2, строк 3, слов 3, ошибок 1\n"

	checkOutput(t, stdout.String(), want)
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

	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	want := path + ": строк 1, слов 2\n" +
		"всего файлов 1, строк 1, слов 2, ошибок 0\n"

	checkOutput(t, stdout.String(), want)
}

func TestRunDeadline(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-timeout=0s", path}, dir, &stdout, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), context.DeadlineExceeded.Error()) {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	checkOutput(t, stdout.String(),
		"всего файлов 0, строк 0, слов 0, ошибок 0\n")
}

func TestRunFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  string
		code int
	}{
		{"help", "-help", 0},
		{"invalid workers", "-workers=abc", 2},
		{"invalid timeout", "-timeout=abc", 2},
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

// имитация ошибки после n записей
type failingWriter struct {
	remaining int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.remaining == 0 {
		return 0, io.ErrClosedPipe
	}

	w.remaining--
	return len(p), nil
}

func TestRunWriteError(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "input.txt", "one two")

	for _, tc := range []struct {
		name      string
		remaining int
	}{
		{"file statistic", 0},
		{"summary", 1},
		{"goroutine statistic", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer

			writer := &failingWriter{remaining: tc.remaining}
			code := run([]string{path}, dir, writer, &stderr)

			if code != 1 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
		})
	}
}
