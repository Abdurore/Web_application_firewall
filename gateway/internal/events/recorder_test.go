package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// fakeInserter records every batch it receives. It can be told to fail or to block.
type fakeInserter struct {
	mu      sync.Mutex
	batches [][]Event
	fail    bool
	gate    chan struct{} // if non-nil, Insert waits on it (simulates a slow database)
}

func (f *fakeInserter) Insert(ctx context.Context, evs []Event) error {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("db down")
	}
	f.batches = append(f.batches, append([]Event(nil), evs...)) // copy: recorder reuses its slice
	return nil
}

func (f *fakeInserter) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, b := range f.batches {
		n += len(b)
	}
	return n
}

func (f *fakeInserter) numBatches() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.batches)
}

var quiet = slog.New(slog.NewJSONHandler(io.Discard, nil))

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func TestFlushesWhenBatchIsFull(t *testing.T) {
	ins := &fakeInserter{}
	r := NewRecorder(ins, nil, quiet, Options{BatchSize: 10, FlushEvery: time.Hour})
	defer r.Close(context.Background())
	for i := 0; i < 25; i++ {
		r.Record(Event{RequestID: "x"})
	}
	waitFor(t, "two full batches", func() bool { return ins.total() == 20 })
	if ins.numBatches() != 2 {
		t.Errorf("batches = %d, want 2", ins.numBatches())
	}
}

func TestFlushesOnTimer(t *testing.T) {
	ins := &fakeInserter{}
	r := NewRecorder(ins, nil, quiet, Options{BatchSize: 100, FlushEvery: 20 * time.Millisecond})
	defer r.Close(context.Background())
	r.Record(Event{RequestID: "a"})
	r.Record(Event{RequestID: "b"})
	waitFor(t, "timer flush", func() bool { return ins.total() == 2 })
}

func TestBufferFullDropsAndNeverBlocks(t *testing.T) {
	ins := &fakeInserter{gate: make(chan struct{})} // database "hangs"
	r := NewRecorder(ins, nil, quiet, Options{Buffer: 5, BatchSize: 1, FlushEvery: time.Hour, InsertTimeout: time.Hour})

	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			r.Record(Event{})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Record blocked while the database was stuck")
	}
	// 1 event is stuck inside Insert, 5 wait in the buffer, the rest are dropped.
	if r.Dropped() < 90 {
		t.Errorf("dropped = %d, want >= 90", r.Dropped())
	}
	close(ins.gate)
	_ = r.Close(context.Background())
}

func TestInsertErrorsAreCountedAndRecorderKeepsRunning(t *testing.T) {
	ins := &fakeInserter{fail: true}
	r := NewRecorder(ins, nil, quiet, Options{BatchSize: 2, FlushEvery: time.Hour})
	defer r.Close(context.Background())
	r.Record(Event{})
	r.Record(Event{})
	waitFor(t, "failure counted", func() bool { return r.Failed() == 2 })

	ins.mu.Lock()
	ins.fail = false // database comes back
	ins.mu.Unlock()
	r.Record(Event{})
	r.Record(Event{})
	waitFor(t, "writes resume", func() bool { return ins.total() == 2 })
}

func TestCloseFlushesEverything(t *testing.T) {
	ins := &fakeInserter{}
	r := NewRecorder(ins, nil, quiet, Options{BatchSize: 1000, FlushEvery: time.Hour})
	for i := 0; i < 250; i++ {
		r.Record(Event{})
	}
	if err := r.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ins.total() != 250 {
		t.Errorf("flushed %d of 250 on close", ins.total())
	}
	_ = r.Close(context.Background()) // closing twice is safe
}

func TestCloseGivesUpAfterDeadline(t *testing.T) {
	ins := &fakeInserter{gate: make(chan struct{})}
	r := NewRecorder(ins, nil, quiet, Options{BatchSize: 1, FlushEvery: time.Hour, InsertTimeout: time.Hour})
	r.Record(Event{})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := r.Close(ctx); err == nil {
		t.Error("Close should report the deadline when the database hangs")
	}
	close(ins.gate)
}

func TestRecordPublishesToHub(t *testing.T) {
	hub := NewHub(5)
	ch, unsub, _ := hub.Subscribe()
	defer unsub()
	r := NewRecorder(&fakeInserter{fail: true}, hub, quiet, Options{})
	defer r.Close(context.Background())
	r.Record(Event{RequestID: "live"})
	select {
	case ev := <-ch:
		if ev.RequestID != "live" {
			t.Errorf("got %q", ev.RequestID)
		}
	case <-time.After(time.Second):
		t.Fatal("live stream did not get the event (must work even when the DB fails)")
	}
}
