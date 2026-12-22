package fileproc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

func TestCountFile(t *testing.T) {
	dir := t.TempDir()

	for _, tc := range []struct {
		name, body   string
		lines, words int
	}{
		{"empty", "", 0, 0},
		{"blank", "\n\n", 2, 0},
		{"spaces", " \t\r\n\t ", 2, 0},
		{"unicode", "раз\u00a0два\t三\r\n\nчетыре", 3, 4},
		{"trailing", "один\n", 1, 1},
		{"no newline", "один два", 1, 2},
		{"long", strings.Repeat("a", 128<<10) + " b", 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFile(t, dir, tc.name, tc.body)
			want := Stat{path, tc.lines, tc.words, nil}
			got := countFile(path)

			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}

	if stat := countFile(dir); stat.Err == nil {
		t.Fatal("expected read error for directory")
	}
}

func TestProcess(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a", "a b\n")
	b := writeFile(t, dir, "b", "\n\nc")
	missing := filepath.Join(dir, "missing")

	paths := []string{b, missing, a, b}
	want := []Stat{{a, 1, 2, nil}, {b, 3, 1, nil}, {b, 3, 1, nil}}

	for _, tc := range []struct {
		name string
		run  func([]string, int) []Stat
	}{
		{"fanin", Process},
		{"mutex", ProcessMutex},
	} {
		for _, workers := range []int{-1, 0, 1, 3, 8} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, workers), func(t *testing.T) {
				got := tc.run(paths, workers)

				if len(got) != len(paths) || !slices.Equal(got[:3], want) {
					t.Fatalf("unexpected results: %+v", got)
				}
				if got[3].Path != missing || !errors.Is(got[3].Err, os.ErrNotExist) {
					t.Fatalf("unexpected error result: %+v", got[3])
				}
			})
		}
	}
}

func TestProcessEdgeCases(t *testing.T) {
	if len(Process(nil, 0)) != 0 || len(ProcessMutex(nil, 0)) != 0 {
		t.Fatal("expected empty result")
	}
}

func TestTotal(t *testing.T) {
	stats := []Stat{
		{"a", 2, 3, nil},
		{"b", 10, 10, os.ErrPermission},
		{"c", 1, 2, nil},
	}

	if l, w, f := Total(stats); l != 3 || w != 5 || f != 1 {
		t.Fatalf("got %d %d %d", l, w, f)
	}

	if l, w, f := Total(nil); l != 0 || w != 0 || f != 0 {
		t.Fatal("expected zero totals")
	}
}
