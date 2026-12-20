package worker

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testTimeout = 3 * time.Second

func TestPoolLimitsConcurrencyAndQueue(t *testing.T) {
	started := make(chan int64, 4)
	release := make(chan struct{})

	pool, _ := startTestPool(t, 2, 1, func(ctx context.Context, id int64) error {
		started <- id

		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	require.True(t, pool.TrySubmit(1))
	requireTaskID(t, started, 1)

	require.True(t, pool.TrySubmit(2))
	requireTaskID(t, started, 2)

	//оба воркера заняты, в очереди остается место
	require.True(t, pool.TrySubmit(3))
	require.False(t, pool.TrySubmit(4))
	require.Empty(t, started)

	close(release)

	//после освобождения воркера идет задача из очереди
	requireTaskID(t, started, 3)
}

func TestPoolStopsOnCancellation(t *testing.T) {
	started := make(chan int64, 2)
	finished := make(chan int64, 2)

	pool, cancel := startTestPool(t, 1, 2, func(ctx context.Context, id int64) error {
		started <- id
		<-ctx.Done()
		finished <- id
		return ctx.Err()
	})

	require.True(t, pool.TrySubmit(1))
	requireTaskID(t, started, 1)

	require.True(t, pool.TrySubmit(2))

	//занятый воркер еще не завершился
	waitCtx, waitCancel := context.WithTimeout(t.Context(), 0)
	defer waitCancel()

	require.ErrorIs(t, pool.Wait(waitCtx), context.DeadlineExceeded)

	cancel()

	ctx, stop := context.WithTimeout(t.Context(), testTimeout)
	defer stop()

	require.NoError(t, pool.Wait(ctx))
	requireTaskID(t, finished, 1)
	require.Empty(t, started)
	require.False(t, pool.TrySubmit(3))
}

func TestPoolContinuesAfterProcessingError(t *testing.T) {
	started := make(chan int64, 2)

	pool, _ := startTestPool(t, 1, 1, func(_ context.Context, id int64) error {
		started <- id
		if id == 1 {
			return context.DeadlineExceeded
		}
		return nil
	})

	require.True(t, pool.TrySubmit(1))
	requireTaskID(t, started, 1)

	require.True(t, pool.TrySubmit(2))
	requireTaskID(t, started, 2)
}

func TestStartInvalidConfiguration(t *testing.T) {
	tests := []struct {
		workers   int
		queueSize int
	}{
		{0, 1},
		{-1, 1},
		{1, 0},
		{1, -1},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	for _, tt := range tests {
		pool, err := Start(
			t.Context(),
			tt.workers,
			tt.queueSize,
			func(context.Context, int64) error { return nil },
			logger,
		)

		require.Error(t, err)
		require.Nil(t, pool)
	}
}

func startTestPool(t *testing.T, workers, queueSize int, process func(context.Context, int64) error) (*Pool, context.CancelFunc) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	pool, err := Start(ctx, workers, queueSize, process, logger)
	require.NoError(t, err)

	t.Cleanup(func() {
		cancel()

		ctx, stop := context.WithTimeout(context.Background(), testTimeout)
		defer stop()

		require.NoError(t, pool.Wait(ctx))
	})

	return pool, cancel
}

func requireTaskID(t *testing.T, tasks <-chan int64, expected int64) {
	t.Helper()

	select {
	case id := <-tasks:
		require.Equal(t, expected, id)
	case <-time.After(testTimeout):
		t.Fatal("task was not received")
	}
}
