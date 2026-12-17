package lsp

import (
	"strings"
	"testing"
)

// A burst of changes to a full-sync document sends the text once.
func TestAppendDidChangeFullSyncKeepsLastText(t *testing.T) {
	lines := [][]byte{[]byte(strings.Repeat("x", 100)), []byte("y")}
	d := NewDocument("u", "x", capsFor(PositionEncodingUTF8, SyncFull), 0, lines)
	var batch *DidChangeParams
	for v := uint64(1); v <= 50; v++ {
		p, err := d.Apply(Change{Kind: ChangeInsert, Version: v, Start: Pos{Row: 1, Col: 0}, Text: [][]byte{[]byte("z")}})
		if err != nil {
			t.Fatal(err)
		}
		batch = appendDidChange(batch, p)
	}
	if n := len(batch.ContentChanges); n != 1 {
		t.Fatalf("%d changes, want 1", n)
	}
	if got := batch.ContentChanges[0].Text; got != string(d.Text()) {
		t.Fatalf("text %q, want the latest %q", got, d.Text())
	}
	if batch.TextDocument.Version != 50 {
		t.Fatalf("version %d, want 50", batch.TextDocument.Version)
	}
}

// Incremental changes are all kept, in order.
func TestAppendDidChangeIncrementalKeepsAll(t *testing.T) {
	d := NewDocument("u", "x", capsFor(PositionEncodingUTF8, SyncIncremental), 0, [][]byte{[]byte("ab")})
	var batch *DidChangeParams
	for v := uint64(1); v <= 3; v++ {
		p, err := d.Apply(Change{Kind: ChangeInsert, Version: v, Start: Pos{Row: 0, Col: 0}, Text: [][]byte{[]byte("z")}})
		if err != nil {
			t.Fatal(err)
		}
		batch = appendDidChange(batch, p)
	}
	if n := len(batch.ContentChanges); n != 3 {
		t.Fatalf("%d changes, want 3", n)
	}
	for _, c := range batch.ContentChanges {
		if c.Range == nil {
			t.Fatal("an incremental change has no range")
		}
	}
}
