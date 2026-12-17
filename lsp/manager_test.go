package lsp

// Tests of the whole Manager: a real server process (this test binary run as
// a fake language server, see TestMain), the session goroutine, didOpen /
// didChange / didClose and Shutdown.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const fakeServerEnv = "GE_LSP_FAKE_SERVER" // the textDocumentSync kind to announce
const fakeLogEnv = "GE_LSP_FAKE_LOG"

func TestMain(m *testing.M) {
	if kind := os.Getenv(fakeServerEnv); kind != "" {
		runFakeServer(kind, os.Getenv(fakeLogEnv))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runFakeServer answers initialize and shutdown, logs every notification as
// one JSON line {"method":..., "params":...} and exits on exit.
func runFakeServer(kind, logPath string) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(2)
	}
	var mu sync.Mutex
	logLine := func(method string, params json.RawMessage) {
		mu.Lock()
		defer mu.Unlock()
		b, _ := json.Marshal(map[string]any{"method": method, "params": params})
		_, _ = f.Write(append(b, '\n'))
		_ = f.Sync()
	}
	done := make(chan struct{})
	var once sync.Once
	conn := NewConn(os.Stdin, os.Stdout, Handler{
		Request: func(ctx context.Context, method string, params json.RawMessage) (any, error) {
			switch method {
			case "initialize":
				return json.RawMessage(`{"capabilities":{"textDocumentSync":` + kind + `}}`), nil
			case "shutdown":
				logLine(method, nil)
				return nil, nil
			}
			return nil, &ResponseError{Code: CodeMethodNotFound, Message: method}
		},
		Notification: func(method string, params json.RawMessage) {
			logLine(method, params)
			if method == "exit" {
				once.Do(func() { close(done) })
			}
		},
	})
	conn.Start()
	select {
	case <-done:
	case <-conn.Done():
	case <-time.After(30 * time.Second):
	}
}

// fakeBuffer is a Buffer whose UI goroutine is the test goroutine.
type fakeBuffer struct {
	path      string
	rows      [][]byte
	version   uint64
	listeners map[int]func(Change)
	next      int
}

func (b *fakeBuffer) Key() any        { return b }
func (b *fakeBuffer) Path() string    { return b.path }
func (b *fakeBuffer) Version() uint64 { return b.version }
func (b *fakeBuffer) Snapshot() ([][]byte, uint64) {
	out := make([][]byte, len(b.rows))
	for i, r := range b.rows {
		out[i] = append([]byte(nil), r...)
	}
	return out, b.version
}
func (b *fakeBuffer) AddChangeListener(fn func(Change)) func() {
	if b.listeners == nil {
		b.listeners = map[int]func(Change){}
	}
	id := b.next
	b.next++
	b.listeners[id] = fn
	return func() { delete(b.listeners, id) }
}
func (b *fakeBuffer) AddSaveListener(fn func()) func() { return func() {} }

// insert puts text at the start of row and notifies the listeners.
func (b *fakeBuffer) insert(row int, text string) {
	b.rows[row] = append([]byte(text), b.rows[row]...)
	b.version++
	c := Change{Version: b.version, Kind: ChangeInsert, Start: Pos{Row: row}, Text: [][]byte{[]byte(text)}}
	for _, fn := range b.listeners {
		fn(c)
	}
}

type loggedMessage struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func readLog(t *testing.T, path string) []loggedMessage {
	t.Helper()
	b, _ := os.ReadFile(path)
	var out []loggedMessage
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var m loggedMessage
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

type managerHarness struct {
	t       *testing.T
	m       *Manager
	log     string
	mu      sync.Mutex
	pending []func()
}

func newManagerHarness(t *testing.T, syncKind string) *managerHarness {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	h := &managerHarness{t: t, log: filepath.Join(dir, "server.log")}
	m, err := NewManager(ManagerOptions{
		RootPath: dir,
		Servers: func(string) (ServerConfig, bool) {
			return ServerConfig{
				Command: exe,
				Args:    []string{"-test.run=^$"},
				Env:     []string{fakeServerEnv + "=" + syncKind, fakeLogEnv + "=" + h.log},
			}, true
		},
		Dispatch: func(f func()) { h.mu.Lock(); h.pending = append(h.pending, f); h.mu.Unlock() },
	})
	if err != nil {
		t.Fatal(err)
	}
	h.m = m
	return h
}

// pump runs what was dispatched to the UI goroutine.
func (h *managerHarness) pump() {
	h.mu.Lock()
	q := h.pending
	h.pending = nil
	h.mu.Unlock()
	for _, f := range q {
		f()
	}
}

// waitLog waits until ok holds for the log of the server.
func (h *managerHarness) waitLog(what string, ok func([]loggedMessage) bool) []loggedMessage {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		h.pump()
		msgs := readLog(h.t, h.log)
		if ok(msgs) {
			return msgs
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s; log: %+v", what, msgs)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func lastChangeVersion(msgs []loggedMessage) (int, int) { // version, didChange count
	v, n := -1, 0
	for _, m := range msgs {
		if m.Method != "textDocument/didChange" {
			continue
		}
		n++
		var p DidChangeParams
		_ = json.Unmarshal(m.Params, &p)
		v = int(p.TextDocument.Version)
	}
	return v, n
}

func testManagerLifecycle(t *testing.T, syncKind string) []loggedMessage {
	h := newManagerHarness(t, syncKind)
	buf := &fakeBuffer{path: filepath.Join(t.TempDir(), "a.x"), rows: [][]byte{[]byte("one"), []byte("two")}}

	if err := h.m.Open(buf, "x"); err != nil {
		t.Fatal(err)
	}
	h.waitLog("didOpen", func(ms []loggedMessage) bool {
		for _, m := range ms {
			if m.Method == "textDocument/didOpen" {
				return true
			}
		}
		return false
	})

	const n = 30
	for i := 0; i < n; i++ {
		buf.insert(i%2, fmt.Sprint(i%10))
	}
	h.waitLog("the last didChange", func(ms []loggedMessage) bool {
		v, _ := lastChangeVersion(ms)
		return v == n
	})

	h.m.Close(buf)
	h.waitLog("didClose", func(ms []loggedMessage) bool {
		for _, m := range ms {
			if m.Method == "textDocument/didClose" {
				return true
			}
		}
		return false
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	if err := h.m.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("Shutdown took %v", d)
	}
	msgs := h.waitLog("shutdown and exit", func(ms []loggedMessage) bool {
		got := map[string]bool{}
		for _, m := range ms {
			got[m.Method] = true
		}
		return got["shutdown"] && got["exit"]
	})
	h.pump()
	return msgs
}

// With incremental sync every change reaches the server, in order.
func TestManagerLifecycleIncremental(t *testing.T) {
	msgs := testManagerLifecycle(t, "2")
	changes := 0
	for _, m := range msgs {
		if m.Method != "textDocument/didChange" {
			continue
		}
		var p DidChangeParams
		_ = json.Unmarshal(m.Params, &p)
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				t.Fatal("incremental change without a range")
			}
			changes++
		}
	}
	if changes != 30 {
		t.Fatalf("%d changes reached the server, want 30", changes)
	}
}

// With full sync each didChange carries the text once, and the last one is
// the final text.
func TestManagerLifecycleFull(t *testing.T) {
	msgs := testManagerLifecycle(t, "1")
	var last string
	for _, m := range msgs {
		if m.Method != "textDocument/didChange" {
			continue
		}
		var p DidChangeParams
		_ = json.Unmarshal(m.Params, &p)
		if len(p.ContentChanges) != 1 {
			t.Fatalf("a didChange carries %d texts, want 1", len(p.ContentChanges))
		}
		last = p.ContentChanges[0].Text
	}
	// insert alternated rows 0 and 1, each digit prepended.
	var r0, r1 string
	for i := 0; i < 30; i++ {
		if i%2 == 0 {
			r0 = fmt.Sprint(i%10) + r0
		} else {
			r1 = fmt.Sprint(i%10) + r1
		}
	}
	if want := r0 + "one\n" + r1 + "two"; last != want {
		t.Fatalf("final text %q, want %q", last, want)
	}
}
