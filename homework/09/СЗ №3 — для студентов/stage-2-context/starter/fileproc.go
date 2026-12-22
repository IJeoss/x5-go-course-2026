package fileproc

import "context"

// Stat — статистика одного файла. Err содержит ошибку его обработки.
type Stat struct {
	Path  string
	Lines int
	Words int
	Err   error
}

// countFile считает строки и слова в одном файле.
func countFile(ctx context.Context, path string) Stat {
	// TODO: реализуйте обработку файла по условиям этапа.
	panic("TODO")
}

// Process обрабатывает файлы фиксированным числом воркеров.
func Process(ctx context.Context, paths []string, workers int) ([]Stat, error) {
	// TODO: реализуйте требования этапа.
	panic("TODO")
}

// Total суммирует счётчики успешных файлов и отдельно считает ошибки.
func Total(stats []Stat) (lines, words, failed int) {
	// TODO: реализуйте сводку.
	panic("TODO")
}
