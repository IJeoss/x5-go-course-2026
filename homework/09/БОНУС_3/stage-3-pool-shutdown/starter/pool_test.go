package workerpool

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testTimeout = 3 * time.Second

func submit(t *testing.T, p *Pool, task func()) {
	t.Helper()

	if err := p.Submit(task); err != nil {
		t.Fatal(err)
	}
}

func shutdown(t *testing.T, p *Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	if err := p.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for signal")
	}
}

func TestPoolProcessesAll(t *testing.T) {
	p := New(4, 8)
	var hits [100]atomic.Int32

	for i := range hits {
		submit(t, p, func() {
			hits[i].Add(1)
		})
	}

	shutdown(t, p)

	for i := range hits {
		if n := hits[i].Load(); n != 1 {
			t.Errorf("task %d ran %d times", i, n)
		}
	}
}

func TestPoolBoundedConcurrency(t *testing.T) {
	const workers = 3

	p := New(workers, 10)
	started := make(chan struct{}, 10)
	release := make(chan struct{})
	releaseTasks := sync.OnceFunc(func() { close(release) })

	t.Cleanup(func() {
		releaseTasks()
		shutdown(t, p)
	})

	var active, violations atomic.Int32

	for range 10 {
		submit(t, p, func() {
			if active.Add(1) > workers {
				violations.Add(1)
			}
			defer active.Add(-1)

			started <- struct{}{}
			<-release
		})
	}

	for range workers {
		waitSignal(t, started)
	}

	if n := active.Load(); n != workers {
		t.Fatalf("active tasks: %d, want %d", n, workers)
	}

	releaseTasks()
	shutdown(t, p)

	if violations.Load() != 0 || active.Load() != 0 {
		t.Fatalf("violations=%d active=%d",
			violations.Load(), active.Load())
	}
}

func TestPoolBackpressure(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop bool
	}{
		{"resume", false},
		{"shutdown", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New(1, 1)
			started := make(chan struct{})
			release := make(chan struct{})
			releaseTasks := sync.OnceFunc(func() { close(release) })

			t.Cleanup(func() {
				releaseTasks()
				shutdown(t, p)
			})

			var ran atomic.Int32

			submit(t, p, func() {
				close(started)
				<-release
			})
			waitSignal(t, started)

			//единственный воркер занят, заполняем очередь
			submit(t, p, func() { ran.Add(1) })

			result := make(chan error, 1)
			go func() {
				result <- p.Submit(func() { ran.Add(1) })
			}()

			//убеждаемся что отправитель уже вошел в Submit
			deadline := time.Now().Add(testTimeout)

			for p.senders.TryLock() {
				p.senders.Unlock()

				select {
				case err := <-result:
					t.Fatalf("submit returned early: %v", err)
				default:
				}

				if time.Now().After(deadline) {
					t.Fatal("submit did not start")
				}
				runtime.Gosched()
			}

			if tc.stop {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				if err := p.Shutdown(ctx); !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			} else {
				releaseTasks()
			}

			select {
			case err := <-result:
				if tc.stop && !errors.Is(err, ErrPoolClosed) {
					t.Fatalf("expected ErrPoolClosed, got %v", err)
				}
				if !tc.stop && err != nil {
					t.Fatal(err)
				}
			case <-time.After(testTimeout):
				t.Fatal("submit remained blocked")
			}

			releaseTasks()
			shutdown(t, p)

			want := int32(2)
			if tc.stop {
				want = 1
			}

			if got := ran.Load(); got != want {
				t.Fatalf("ran %d tasks, want %d", got, want)
			}
		})
	}
}

func TestPoolShutdown(t *testing.T) {
	const tasks, shutdowns = 100, 5

	p := New(4, 3)
	start := make(chan struct{})
	done := make(chan struct{})

	var wg sync.WaitGroup
	var accepted [tasks]bool
	var hits [tasks]atomic.Int32

	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	wg.Add(tasks + shutdowns)

	for i := range tasks {
		go func() {
			defer wg.Done()
			<-start

			err := p.Submit(func() {
				hits[i].Add(1)
			})

			switch {
			case err == nil:
				accepted[i] = true
			case !errors.Is(err, ErrPoolClosed):
				t.Error(err)
			}
		}()
	}

	for range shutdowns {
		go func() {
			defer wg.Done()
			<-start

			if err := p.Shutdown(ctx); err != nil {
				t.Error(err)
			}
		}()
	}

	go func() {
		wg.Wait()
		close(done)
	}()

	close(start)
	waitSignal(t, done)

	shutdown(t, p)

	//проверяем каждую задачу отдельно
	for i, ok := range accepted {
		want := int32(0)
		if ok {
			want = 1
		}

		if got := hits[i].Load(); got != want {
			t.Errorf("task %d: accepted=%t ran=%d", i, ok, got)
		}
	}

	if err := p.Submit(func() {}); !errors.Is(err, ErrPoolClosed) {
		t.Fatal(err)
	}

	//повторный останов уже завершенного пула
	expired, stop := context.WithCancel(context.Background())
	stop()

	if err := p.Shutdown(expired); err != nil {
		t.Fatal(err)
	}
}

func TestPoolShutdownTimeout(t *testing.T) {
	p := New(1, 1)
	release := make(chan struct{})
	releaseTasks := sync.OnceFunc(func() { close(release) })

	t.Cleanup(func() {
		releaseTasks()
		shutdown(t, p)
	})

	var drained atomic.Bool

	submit(t, p, func() { <-release })
	submit(t, p, func() { drained.Store(true) })

	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()

	if err := p.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}

	releaseTasks()
	waitSignal(t, p.done)

	if !drained.Load() {
		t.Fatal("lost queued task")
	}
}

func TestPoolNoLeak(t *testing.T) {
	for range 20 {
		p := New(0, -1)

		if cap(p.jobs) != 0 {
			t.Fatal("expected unbuffered queue")
		}

		submit(t, p, func() {})
		shutdown(t, p)
		waitSignal(t, p.done)
	}
}
