package fileproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
		{"unicode", "раз\u00a0два\t三\r\n\nчетыре", 3, 4}, //三 (сан) - 3
		{"trailing", "один\n", 1, 1},
		{"no newline", "один два", 1, 2},
		{"long", strings.Repeat("a", 128<<10) + " b", 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFile(t, dir, tc.name, tc.body)
			want := Stat{path, tc.lines, tc.words, nil}
			got := countFile(context.Background(), path)

			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}

	if stat := countFile(context.Background(), dir); stat.Err == nil {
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

	for _, workers := range []int{-1, 0, 1, 3, 8} {
		t.Run(fmt.Sprintf("workers=%d", workers), func(t *testing.T) {
			got, err := Process(context.Background(), paths, workers)
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != len(paths) || !slices.Equal(got[:3], want) {
				t.Fatalf("unexpected results: %+v", got)
			}

			if got[3].Path != missing || !errors.Is(got[3].Err, os.ErrNotExist) {
				t.Fatalf("unexpected error result: %+v", got[3])
			}
		})
	}
}

func TestProcessEdgeCases(t *testing.T) {
	stats, err := Process(context.Background(), nil, 0)

	if err != nil || len(stats) != 0 {
		t.Fatalf("stats=%v err=%v", stats, err)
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

func TestProcessCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, paths := range [][]string{nil, {"missing"}} {
		stats, err := Process(ctx, paths, 1)

		if len(stats) != 0 || !errors.Is(err, context.Canceled) {
			t.Fatalf("stats=%v err=%v", stats, err)
		}
	}

	if stat := countFile(ctx, "missing"); !errors.Is(stat.Err, context.Canceled) {
		t.Fatalf("unexpected stat: %+v", stat)
	}
}

func TestProcessTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()

	for _, paths := range [][]string{nil, {"missing"}} {
		stats, err := Process(ctx, paths, 4)

		if len(stats) != 0 || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("stats=%v err=%v", stats, err)
		}
	}
}

// отменяем контекст при чтении данных
type cancelReader struct {
	source io.Reader
	cancel context.CancelFunc
}

func (r cancelReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	r.cancel()
	return n, err
}

func TestCountFileCancelDuringRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reader := cancelReader{
		source: strings.NewReader("one two\nthree"),
		cancel: cancel,
	}

	stat := countReader(ctx, "input", reader)

	if stat.Path != "input" || !errors.Is(stat.Err, context.Canceled) {
		t.Fatalf("unexpected stat: %+v", stat)
	}
}

func TestProcessNoLeak(t *testing.T) {
	const workers = 3

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, workers)
	done := make(chan struct{})
	var finished atomic.Int32

	var stats []Stat
	var err error

	go func() {
		defer close(done)

		paths := []string{"first", "a", "b", "c", "pending"}

		stats, err = process(ctx, paths, workers,
			func(ctx context.Context, path string) Stat {
				if path == "first" {
					return Stat{Path: path, Lines: 1, Words: 2}
				}

				started <- struct{}{}
				defer finished.Add(1)

				<-ctx.Done()
				return Stat{Path: path, Err: ctx.Err()}
			})
	}()

	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()

	//все воркеры заняты, первый результат уже собран
	for range workers {
		select {
		case <-started:
		case <-timer.C:
			t.Fatal("workers did not start")
		}
	}

	cancel()

	select {
	case <-done:
	case <-timer.C:
		t.Fatal("process did not stop")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if finished.Load() != workers {
		t.Fatalf("finished workers: %d", finished.Load())
	}

	want := []Stat{{"first", 1, 2, nil}}
	if !slices.Equal(stats, want) {
		t.Fatalf("unexpected partial results: %+v", stats)
	}
}
