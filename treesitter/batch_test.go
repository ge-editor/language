//go:build cts

package treesitter

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/gecore/lang"
)

type goTestMode struct{}

func (goTestMode) Name() string                        { return "go" }
func (goTestMode) HasMatchingExtension(string) bool    { return false }
func (goTestMode) IsFormattingBeforeSave() bool        { return false }
func (goTestMode) Formatting(b []byte) ([]byte, error) { return b, nil }
func (goTestMode) GetDefaultTabWidth() int             { return 4 }
func (goTestMode) GetTabWidth() int                    { return 4 }
func (goTestMode) SetTabWidth(int)                     {}
func (goTestMode) GetDefaultSoftTab() bool             { return true }
func (goTestMode) GetSoftTab() bool                    { return true }
func (goTestMode) SetSoftTab(bool)                     {}
func (goTestMode) RecommendedColumnWidth() int         { return 80 }
func (goTestMode) PageLineCount() int                  { return 0 }
func (goTestMode) ShowTrailingWhitespace() bool        { return false }

// Bursts of edits, recorded on the tree and parsed once per batch by the
// Worker, give the spans of a parse of the final text from scratch.
func TestWorkerBatchesMatchFullParse(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("package p\n\n")
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, "func f%d(a int) string {\n\t// note %d\n\treturn \"s%d\"\n}\n\n", i, i, i)
	}
	eb := editbuffer.NewEditBuffer(nil)
	if err := eb.LoadFrom(strings.NewReader(sb.String())); err != nil {
		t.Fatal(err)
	}
	var m lang.Mode = goTestMode{}
	eb.SetLangMode(&m)

	var mu sync.Mutex
	var queue []func()
	dispatch := func(f func()) { mu.Lock(); queue = append(queue, f); mu.Unlock() }
	pump := func() {
		mu.Lock()
		q := queue
		queue = nil
		mu.Unlock()
		for _, f := range q {
			f()
		}
	}
	layer := highlight.NewHighlightsLayer()
	unsub := syntax.Subscribe(eb, layer, highlight.LayerSyntax, dispatch)
	defer syntax.Release(eb)
	defer unsub()

	layerSpans := func() []highlight.Span {
		n := layer.SpanLength(highlight.LayerSyntax)
		out := make([]highlight.Span, 0, n)
		for i := 0; i < n; i++ {
			if tpl := layer.GetSpanTemplate(highlight.LayerSyntax, i); tpl != nil && *tpl != nil {
				out = append(out, *(*tpl).GetSpan())
			}
		}
		return out
	}
	fresh := func() []highlight.Span {
		p := NewGoParser()
		defer p.Close()
		p.Parse(t.Context(), []byte(eb.Rows().JoinString([]byte{'\n'})))
		return p.Spans()
	}
	same := func(a, b []highlight.Span) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Start != b[i].Start || a[i].End != b[i].End || a[i].Color != b[i].Color {
				return false
			}
		}
		return true
	}

	r := rand.New(rand.NewSource(7))
	words := []string{"x", "// c", "\"q\"", "\n", "func g() {}\n", "return", " ", "{", "}"}
	for round := 0; round < 15; round++ {
		for i := 0; i < 1+r.Intn(200); i++ {
			rows := eb.Rows()
			row := r.Intn(rows.Length())
			n := len(rows.Row(row).Bytes())
			col := 0
			if n > 0 {
				col = r.Intn(n + 1)
			}
			if r.Intn(3) == 0 && col < n {
				eb.RemoveRegion(editbuffer.RowsPos{RowIndex: row, ColIndex: col}, editbuffer.RowsPos{RowIndex: row, ColIndex: col + 1})
				continue
			}
			w := words[r.Intn(len(words))]
			var ins editbuffer.Rows_
			for _, part := range strings.Split(w, "\n") {
				ins = append(ins, []byte(part))
			}
			eb.InsertRegion(row, col, ins)
		}
		want := fresh()
		deadline := time.Now().Add(10 * time.Second)
		for !same(layerSpans(), want) {
			if time.Now().After(deadline) {
				got := layerSpans()
				t.Fatalf("round %d: %d spans in the layer, %d from a full parse", round, len(got), len(want))
			}
			time.Sleep(10 * time.Millisecond)
			pump()
		}
	}
}
