package processor

import "sync"

type Totals struct {
	Lines int
	Words int
}

type accumulator struct {
	mu     sync.Mutex
	totals Totals
}

// ProcessFiles возвращает по результату на каждый переданный путь.
// Получатель читает канал до закрытия.
func ProcessFiles(paths []string, workers int) <-chan Result {
	results, _ := ProcessFilesWithTotals(paths, workers)
	return results
}

// ProcessFilesWithTotals возвращает результаты и итоговые суммы.
// Сначала нужно прочитать results до закрытия, затем totals.
func ProcessFilesWithTotals(paths []string, workers int) (<-chan Result, <-chan Totals) {
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan string)
	results := make(chan Result)
	totals := make(chan Totals, 1)

	var stats accumulator
	var wg sync.WaitGroup
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			processJobs(jobs, results, &stats)
		}()
	}

	go func() {
		defer close(jobs)
		for _, path := range paths {
			jobs <- path
		}
	}()

	go func() {
		wg.Wait()
		totals <- stats.totals
		close(totals)
		close(results)
	}()

	return results, totals
}

func processJobs(jobs <-chan string, results chan<- Result, stats *accumulator) {
	for path := range jobs {
		result := analyzeFile(path)
		if result.Err == nil {
			stats.add(result)
		}
		results <- result
	}
}

func (a *accumulator) add(result Result) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.totals.Lines += result.Lines
	a.totals.Words += result.Words
}
