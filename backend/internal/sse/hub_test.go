package sse

import "testing"

func TestHubPublishesAndUnsubscribes(t *testing.T) {
	h := NewHub()
	ch, cancel := h.Subscribe(1)
	h.Publish(Event{ID: "e1"})
	if got := <-ch; got.ID != "e1" {
		t.Fatalf("got %#v", got)
	}
	cancel()
	h.Publish(Event{ID: "e2"})
	if _, ok := <-ch; ok {
		t.Fatal("channel should be closed")
	}
}

func TestHubDropsWhenSubscriberIsSlow(t *testing.T) {
	h := NewHub()
	_, cancel := h.Subscribe(1)
	defer cancel()
	h.Publish(Event{ID: "1"})
	h.Publish(Event{ID: "2"})
}
