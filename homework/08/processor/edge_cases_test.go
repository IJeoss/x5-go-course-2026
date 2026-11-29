package processor

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestProcessFilesRepeated(t *testing.T) {
	path := filepath.Join("..", "testdata", "orders-a.txt")
	paths := []string{path, path, path}

	count := 0
	for result := range ProcessFiles(paths, 2) {
		isValid := result.Err == nil && result.Path == path && result.Lines == 3 && result.Words == 5
		if !isValid {
			t.Fatalf("неожиданный результат: %+v", result)
		}

		count++
	}
	if count != len(paths) {
		t.Fatalf("получено %d результатов, ожидается %d", count, len(paths))
	}
}

func TestProcessFilesContinuesAfterError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.txt")
	path := filepath.Join("..", "testdata", "orders-b.txt")
	paths := []string{missing, path}

	got := make(map[string]Result)
	for result := range ProcessFiles(paths, 1) {
		if _, exists := got[result.Path]; exists {
			t.Fatalf("повторный результат для %q", result.Path)
		}
		got[result.Path] = result
	}
	if len(got) != len(paths) {
		t.Fatalf("получено %d результатов, ожидается %d", len(got), len(paths))
	}
	if !errors.Is(got[missing].Err, fs.ErrNotExist) {
		t.Fatalf("ожидается ошибка отсутствия файла, получено %v", got[missing].Err)
	}

	result := got[path]
	isValid := result.Err == nil && result.Lines == 2 && result.Words == 4

	if !isValid {
		t.Fatalf("неожиданный результат: %+v", result)
	}
}

func TestProcessFilesEmptyInput(t *testing.T) {
	if result, ok := <-ProcessFiles(nil, 3); ok {
		t.Fatalf("ожидается закрытый канал, получено %+v", result)
	}
}

func TestProcessFilesWorkerCount(t *testing.T) {
	path := filepath.Join("..", "testdata", "orders-a.txt")
	tests := []struct {
		name    string
		workers int
	}{
		{"zero", 0},
		{"negative", -2},
		{"more_than_files", 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := 0
			for result := range ProcessFiles([]string{path}, tt.workers) {
				isValid := result.Err == nil && result.Path == path && result.Lines == 3 && result.Words == 5

				if !isValid {
					t.Fatalf("неожиданный результат: %+v", result)
				}
				count++
			}

			if count != 1 {
				t.Fatalf("получено %d результатов, ожидается 1", count)
			}
		})
	}
}
