package lsp

import "testing"

// The events a stopped session did not run are canceled, and so are those
// pushed after it stopped: a request always hears back.
func TestEventQueueShutCancels(t *testing.T) {
	q := newEventQueue()
	canceled, ran := 0, 0
	ev := event{
		run:    func(*Document, *Client) { ran++ },
		cancel: func() { canceled++ },
	}
	q.push(ev)
	q.push(event{save: true}) // no cancel: dropped quietly
	q.shut()
	if canceled != 1 {
		t.Fatalf("canceled %d at shut, want 1", canceled)
	}
	q.push(ev)
	if canceled != 2 || ran != 0 {
		t.Fatalf("after shut: canceled %d, ran %d", canceled, ran)
	}
	if len(q.drain()) != 0 {
		t.Fatal("events kept after shut")
	}
}
