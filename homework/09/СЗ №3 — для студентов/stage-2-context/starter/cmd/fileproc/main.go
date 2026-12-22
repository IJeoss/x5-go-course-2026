package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fileproc"
)

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

func run(args []string, dir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("fileproc", flag.ContinueOnError)
	flags.SetOutput(stderr)

	workers := flags.Int("workers", 4, "число воркеров")
	timeout := flags.Duration("timeout", 5*time.Second, "таймаут обработки")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	paths := flags.Args()
	if len(paths) == 0 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}

		for _, entry := range entries {
			if entry.Type().IsRegular() {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
	}

	before := runtime.NumGoroutine()
	stats, processErr := fileproc.Process(ctx, paths, *workers)
	after := runtime.NumGoroutine()

	for _, stat := range stats {
		if stat.Err != nil {
			_, _ = fmt.Fprintln(stderr, stat.Err)
			continue
		}

		if _, err := fmt.Fprintf(stdout, "%s: строк %d, слов %d\n",
			stat.Path, stat.Lines, stat.Words); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	}

	lines, words, failed := fileproc.Total(stats)
	if _, err := fmt.Fprintf(stdout,
		"всего файлов %d, строк %d, слов %d, ошибок %d\n",
		len(stats), lines, words, failed); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	if _, err := fmt.Fprintf(stdout, "горутин до %d, после %d\n",
		before, after); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	if processErr != nil {
		_, _ = fmt.Fprintln(stderr, "обработка прервана:", processErr)
		return 1
	}

	if failed > 0 {
		return 1
	}
	return 0
}
