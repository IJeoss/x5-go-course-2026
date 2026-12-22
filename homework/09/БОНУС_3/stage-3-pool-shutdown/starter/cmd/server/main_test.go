package main

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
)

func TestRunFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  string
		code int
	}{
		{"help", "-help", 0},
		{"invalid workers", "-workers=abc", 2},
		{"invalid queue", "-queue=abc", 2},
		{"unknown flag", "-unknown", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := run(context.Background(), []string{tc.arg}, &stderr)

			if code != tc.code || stderr.Len() == 0 {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
		})
	}
}

func TestRunAddressError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = ln.Close()
	}()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, tc := range []struct {
		name string
		addr string
	}{
		{"invalid address", "invalid"},
		{"occupied address", ln.Addr().String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := run(ctx, []string{"-addr=" + tc.addr}, &stderr)

			if code != 1 || !strings.Contains(stderr.String(), "ошибка запуска HTTP") {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
		})
	}
}

func TestRunShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var stderr bytes.Buffer

	code := run(ctx, []string{
		"-addr=127.0.0.1:0",
		"-workers=2",
		"-queue=4",
	}, &stderr)

	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	logs := stderr.String()

	start := strings.Index(logs, "HTTP слушает")
	httpStopped := strings.Index(logs, "HTTP остановлен")
	poolStopped := strings.Index(logs, "пул остановлен")

	if start < 0 || httpStopped <= start || poolStopped <= httpStopped {
		t.Fatalf("unexpected shutdown sequence: %q", logs)
	}
}
