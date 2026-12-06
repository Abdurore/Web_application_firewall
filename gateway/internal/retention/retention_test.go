package retention

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeDeleter struct {
	mu    sync.Mutex
	calls []time.Time
}

func (f *fakeDeleter) DeleteOlderThan(_ context.Context, t time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, t)
	return 0, nil
}

func (f *fakeDeleter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func TestRunSweepsAtStartAndOnTickWithCorrectCutoff(t *testing.T) {
	d := &fakeDeleter{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Run(ctx, d, 30, 20*time.Millisecond, slog.New(slog.NewJSONHandler(io.Discard, nil)))
		close(done)
	}()
	time.Sleep(70 * time.Millisecond)
	cancel()
	<-done // Run must stop when the context is cancelled

	if d.count() < 2 {
		t.Fatalf("sweeps = %d, want at least 2 (start + tick)", d.count())
	}
	d.mu.Lock()
	cutoff := d.calls[0]
	d.mu.Unlock()
	want := time.Now().Add(-30 * 24 * time.Hour)
	if diff := cutoff.Sub(want); diff < -time.Second || diff > time.Second {
		t.Errorf("cutoff %v, want about %v", cutoff, want)
	}
}
