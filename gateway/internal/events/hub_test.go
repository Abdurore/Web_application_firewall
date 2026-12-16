package events

import (
	"errors"
	"testing"
	"time"
)

func TestHubDeliversToAllSubscribers(t *testing.T) {
	h := NewHub(10)
	a, ua, _ := h.Subscribe()
	b, ub, _ := h.Subscribe()
	defer ua()
	defer ub()
	h.Publish(Event{RequestID: "1"})
	for _, ch := range []<-chan Event{a, b} {
		if ev := <-ch; ev.RequestID != "1" {
			t.Errorf("got %q", ev.RequestID)
		}
	}
}

func TestUnsubscribeRemovesAndIsIdempotent(t *testing.T) {
	h := NewHub(10)
	ch, unsub, _ := h.Subscribe()
	unsub()
	unsub()
	if h.Count() != 0 {
		t.Errorf("count = %d", h.Count())
	}
	if _, ok := <-ch; ok {
		t.Error("channel should be closed after unsubscribe")
	}
	h.Publish(Event{}) // must not panic on a removed subscriber
}

func TestSlowSubscriberIsDroppedWithoutBlocking(t *testing.T) {
	h := NewHub(10)
	slow, unsubSlow, _ := h.Subscribe() // never reads
	fast, unsubFast, _ := h.Subscribe()
	defer unsubSlow()
	defer unsubFast()

	done := make(chan struct{})
	go func() {
		for i := 0; i < subscriberBuffer+10; i++ {
			h.Publish(Event{})
			<-fast // the fast one keeps up
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked on a slow subscriber")
	}
	if h.Count() != 1 {
		t.Errorf("slow subscriber not dropped, count = %d", h.Count())
	}
	n := 0
	for range slow { // drains the buffered events, then sees the close
		n++
	}
	if n != subscriberBuffer {
		t.Errorf("slow subscriber got %d events before drop, want %d", n, subscriberBuffer)
	}
}

func TestMaxSubscribersAndClose(t *testing.T) {
	h := NewHub(2)
	_, _, _ = h.Subscribe()
	ch, _, _ := h.Subscribe()
	if _, _, err := h.Subscribe(); !errors.Is(err, ErrTooManySubscribers) {
		t.Errorf("err = %v, want ErrTooManySubscribers", err)
	}
	h.Close()
	if _, ok := <-ch; ok {
		t.Error("Close should close subscriber channels")
	}
	if _, _, err := h.Subscribe(); !errors.Is(err, ErrHubClosed) {
		t.Errorf("err = %v, want ErrHubClosed", err)
	}
}
