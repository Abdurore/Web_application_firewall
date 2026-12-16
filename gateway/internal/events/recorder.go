package events

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Inserter is the one thing the recorder needs from storage. Using a tiny interface
// here (instead of the full store) keeps this package independent and easy to test.
type Inserter interface {
	Insert(ctx context.Context, evs []Event) error
}

// Publisher receives every event immediately (the live-stream hub).
type Publisher interface {
	Publish(ev Event)
}

// Options tune the recorder. Zero values mean "use the default".
type Options struct {
	Buffer        int           // events that can wait in memory (default 10000)
	BatchSize     int           // flush when this many are waiting (default 100)
	FlushEvery    time.Duration // ...or this often (default 500ms)
	InsertTimeout time.Duration // max time one database write may take (default 5s)
}

// Recorder saves events without ever slowing down a request:
//
//	request goroutine --Record()--> [buffered channel] --> one writer goroutine --> database
//
// If the channel is full (database slow or down for a long time) the event is dropped
// and counted. Protection always beats bookkeeping.
type Recorder struct {
	ch   chan Event
	ins  Inserter
	pub  Publisher
	log  *slog.Logger
	opts Options

	dropped atomic.Int64 // events lost because the buffer was full
	failed  atomic.Int64 // events lost because the database write failed

	quit      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// NewRecorder starts the background writer.
func NewRecorder(ins Inserter, pub Publisher, log *slog.Logger, o Options) *Recorder {
	if o.Buffer <= 0 {
		o.Buffer = 10000
	}
	if o.BatchSize <= 0 {
		o.BatchSize = 100
	}
	if o.FlushEvery <= 0 {
		o.FlushEvery = 500 * time.Millisecond
	}
	if o.InsertTimeout <= 0 {
		o.InsertTimeout = 5 * time.Second
	}
	r := &Recorder{
		ch: make(chan Event, o.Buffer), ins: ins, pub: pub, log: log, opts: o,
		quit: make(chan struct{}), done: make(chan struct{}),
	}
	go r.loop()
	return r
}

// Record hands an event to the recorder. It never blocks.
func (r *Recorder) Record(ev Event) {
	if r.pub != nil {
		r.pub.Publish(ev) // live stream first: works even when the database is down
	}
	select {
	case r.ch <- ev:
	default: // buffer full: drop instead of making the visitor wait
		r.dropped.Add(1)
	}
}

// Depth is how many events are waiting to be written.
func (r *Recorder) Depth() int { return len(r.ch) }

// Dropped is how many events were lost because the buffer was full.
func (r *Recorder) Dropped() int64 { return r.dropped.Load() }

// Failed is how many events were lost because a database write failed.
func (r *Recorder) Failed() int64 { return r.failed.Load() }

// Close writes everything still buffered, then stops the writer.
// It gives up when ctx expires (so shutdown can never hang forever).
func (r *Recorder) Close(ctx context.Context) error {
	r.closeOnce.Do(func() { close(r.quit) })
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Recorder) loop() {
	defer close(r.done)
	batch := make([]Event, 0, r.opts.BatchSize)
	tick := time.NewTicker(r.opts.FlushEvery)
	defer tick.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), r.opts.InsertTimeout)
		err := r.ins.Insert(ctx, batch)
		cancel()
		if err != nil {
			r.failed.Add(int64(len(batch)))
			r.log.Error("event write failed, batch dropped", "events", len(batch), "error", err.Error())
		}
		batch = batch[:0] // reuse the same memory for the next batch
	}

	for {
		select {
		case ev := <-r.ch:
			batch = append(batch, ev)
			if len(batch) >= r.opts.BatchSize {
				flush()
			}
		case <-tick.C:
			flush()
		case <-r.quit:
			// Drain whatever is still in the channel, then write it all.
			for {
				select {
				case ev := <-r.ch:
					batch = append(batch, ev)
					if len(batch) >= r.opts.BatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}
