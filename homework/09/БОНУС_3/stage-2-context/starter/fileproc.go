package fileproc

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"unicode"
)

// Stat — статистика одного файла. Err содержит ошибку его обработки.
type Stat struct {
	Path  string
	Lines int
	Words int
	Err   error
}

// countFile считает строки и слова в одном файле.
func countFile(ctx context.Context, path string) Stat {
	if err := ctx.Err(); err != nil {
		return Stat{Path: path, Err: err}
	}

	file, err := os.Open(path)
	if err != nil {
		return Stat{Path: path, Err: err}
	}
	defer func() {
		_ = file.Close()
	}()

	return countReader(ctx, path, file)
}

func countReader(ctx context.Context, path string, source io.Reader) Stat {
	stat := Stat{Path: path}
	reader := bufio.NewReader(source)
	inWord, unfinished := false, false

	for {
		//проверка отмены между обработкой файла
		if err := ctx.Err(); err != nil {
			stat.Err = err
			return stat
		}

		r, _, err := reader.ReadRune()
		if errors.Is(err, io.EOF) {
			if unfinished {
				stat.Lines++
			}
			return stat
		}

		if err != nil {
			stat.Err = err
			return stat
		}

		unfinished = r != '\n'
		if r == '\n' {
			stat.Lines++
		}

		space := unicode.IsSpace(r)
		if !space && !inWord {
			stat.Words++
		}
		inWord = !space
	}
}

// Process обрабатывает файлы фиксированным числом воркеров.
func Process(ctx context.Context, paths []string, workers int) ([]Stat, error) {
	return process(ctx, paths, workers, countFile)
}

func process(ctx context.Context, paths []string, workers int, count func(context.Context, string) Stat) ([]Stat, error) {
	if err := ctx.Err(); len(paths) == 0 || err != nil {
		return nil, err
	}

	workers = max(1, workers)
	jobs := make(chan string)
	results := make(chan Stat)

	var wg sync.WaitGroup
	wg.Add(workers + 1)

	//задачник
	go func() {
		defer wg.Done()
		defer close(jobs)

		for _, path := range paths {
			select {
			case jobs <- path:
			case <-ctx.Done():
				return
			}
		}
	}()

	for range workers {
		go func() {
			defer wg.Done()

			for path := range jobs {
				if ctx.Err() != nil {
					return
				}

				stat := count(ctx, path)

				if ctx.Err() != nil {
					return
				}

				select {
				case results <- stat:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	//после завершения всех отправителей
	go func() {
		wg.Wait()
		close(results)
	}()

	stats := make([]Stat, 0, len(paths))
	for stat := range results {
		stats = append(stats, stat)
	}

	sortStats(stats)
	return stats, ctx.Err()
}

func sortStats(stats []Stat) {
	slices.SortFunc(stats, func(a, b Stat) int {
		return cmp.Compare(a.Path, b.Path)
	})
}

// Total суммирует счётчики успешных файлов и отдельно считает ошибки.
func Total(stats []Stat) (lines, words, failed int) {
	for _, stat := range stats {
		if stat.Err != nil {
			failed++
			continue
		}

		lines += stat.Lines
		words += stat.Words
	}
	return lines, words, failed
}
