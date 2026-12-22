package fileproc

import (
	"bufio"
	"cmp"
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
func countFile(path string) Stat {
	stat := Stat{Path: path}
	file, err := os.Open(path)
	if err != nil {
		stat.Err = err
		return stat
	}
	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	reader := bufio.NewReader(file)
	inWord, unfinished := false, false

	for {
		r, _, err := reader.ReadRune()
		if err == io.EOF {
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
func Process(paths []string, workers int) []Stat {
	if len(paths) == 0 {
		return nil
	}

	results := make(chan Stat)
	go func() {
		runWorkers(paths, workers, func(stat Stat) {
			results <- stat
		})
		close(results)
	}()

	stats := make([]Stat, 0, len(paths))
	for stat := range results {
		stats = append(stats, stat)
	}

	sortStats(stats)
	return stats
}

// ProcessMutex собирает статистику в общий слайс под мьютексом
func ProcessMutex(paths []string, workers int) []Stat {
	if len(paths) == 0 {
		return nil
	}

	var mu sync.Mutex
	stats := make([]Stat, 0, len(paths))

	runWorkers(paths, workers, func(stat Stat) {
		mu.Lock()
		stats = append(stats, stat)
		mu.Unlock()
	})

	sortStats(stats)
	return stats
}

func runWorkers(paths []string, workers int, collect func(Stat)) {
	workers = max(1, workers)
	jobs := make(chan string)

	var wg sync.WaitGroup
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			for path := range jobs {
				collect(countFile(path))
			}
		}()
	}

	for _, path := range paths {
		jobs <- path
	}
	close(jobs)
	wg.Wait()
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
