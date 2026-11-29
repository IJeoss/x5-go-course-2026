package processor

import (
	"path/filepath"
	"testing"
)

func TestProcessFilesWithTotals(t *testing.T) {
	first := filepath.Join("..", "testdata", "orders-a.txt")
	second := filepath.Join("..", "testdata", "orders-b.txt")
	empty := filepath.Join("..", "testdata", "empty.txt")
	missing := filepath.Join(t.TempDir(), "missing.txt")

	const repetitions = 32
	repeated := make([]string, repetitions)
	for i := range repeated {
		repeated[i] = first
	}

	tests := []struct {
		name    string
		paths   []string
		workers int
		want    Totals
		failed  int
	}{
		{"all_files", []string{first, second, empty}, 3, Totals{5, 9}, 0},
		{"repeated_paths", repeated, 8, Totals{3 * repetitions, 5 * repetitions}, 0},
		{"mixed_results", []string{missing, second}, 2, Totals{2, 4}, 1},
		{"all_failed", []string{missing, missing}, 2, Totals{}, 2},
		{"empty_input", nil, 3, Totals{}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			results, totals := ProcessFilesWithTotals(tt.paths, tt.workers)
			count, failed := 0, 0

			for result := range results {
				count++
				if result.Err != nil {
					failed++
				}
			}

			if count != len(tt.paths) {
				t.Errorf("получено %d результатов, ожидается %d", count, len(tt.paths))
			}

			if failed != tt.failed {
				t.Errorf("получено %d ошибок, ожидается %d", failed, tt.failed)
			}

			got, ok := <-totals
			if !ok {
				t.Fatal("канал статистики закрыт без результата")
			}

			if got != tt.want {
				t.Errorf("статистика: %+v, ожидается %+v", got, tt.want)
			}

			if _, ok := <-totals; ok {
				t.Fatal("канал статистики вернул больше одного результата")
			}
		})
	}
}
