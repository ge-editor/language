package org

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ge-editor/editorleaf/syntax"
)

func rowsOf(s string) [][]byte {
	var rows [][]byte
	for _, l := range strings.Split(s, "\n") {
		rows = append(rows, []byte(l))
	}
	return rows
}

const sample = `#+TITLE: Test
#+TODO: TODO NEXT(n) | DONE CANCELED
* TODO [#A] First task :work:urgent:
SCHEDULED: <2026-12-03 Thu>
:PROPERTIES:
:ID:       abc
:END:
Some *bold* and /italic/ text, [[https://example.com][a link]].
** NEXT Child one
text
** Child two
- [ ] item
- [X] done item
* DONE Second :home:
#+BEGIN_SRC go
* not a headline? (it is: a headline ends the block)
#+END_SRC
| a | b |
|---+---|
# comment
* CANCELED Third`

func TestParse(t *testing.T) {
	d := Parse(rowsOf(sample))
	if !reflect.DeepEqual(d.Todo, []string{"TODO", "NEXT"}) || !reflect.DeepEqual(d.Done, []string{"DONE", "CANCELED"}) {
		t.Fatalf("keywords %v %v", d.Todo, d.Done)
	}
	kinds := []LineKind{
		LineKeyword, LineKeyword, LineHeadline, LinePlanning, LineDrawerBegin, LineProperty, LineDrawerEnd,
		LineText, LineHeadline, LineText, LineHeadline, LineListItem, LineListItem, LineHeadline,
		LineKeyword, // #+BEGIN_SRC with no #+END_SRC before the next headline: no block
		LineHeadline, LineKeyword, LineTableRow, LineTableRule, LineComment, LineHeadline,
	}
	for i, k := range kinds {
		if d.Lines[i].Kind != k {
			t.Errorf("line %d: kind %d, want %d", i, d.Lines[i].Kind, k)
		}
	}
	h := d.Headlines[0]
	if h.Level != 1 || h.Keyword != "TODO" || h.Done || h.Priority != 'A' || !reflect.DeepEqual(h.Tags, []string{"work", "urgent"}) || h.End != 12 {
		t.Fatalf("headline 0: %+v", h)
	}
	if title := string(rowsOf(sample)[2][h.TitleStart:h.TitleEnd]); title != "First task" {
		t.Fatalf("title %q", title)
	}
	if h := d.Headlines[1]; h.Keyword != "NEXT" || h.Level != 2 || h.End != 9 {
		t.Fatalf("headline 1: %+v", h)
	}
	if h := d.Headlines[3]; h.Keyword != "DONE" || !h.Done || h.Tags[0] != "home" {
		t.Fatalf("headline 3: %+v", h)
	}
	if h := d.Headlines[len(d.Headlines)-1]; h.Keyword != "CANCELED" || !h.Done || h.End != 20 {
		t.Fatalf("last: %+v", h)
	}
}

func TestBlockAndDrawer(t *testing.T) {
	d := Parse(rowsOf("* a\n#+begin_quote\n  :x:\n#+end_quote\n:LOGBOOK:\nlog\n:END:"))
	want := []LineKind{LineHeadline, LineBlockBegin, LineBlock, LineBlockEnd, LineDrawerBegin, LineDrawer, LineDrawerEnd}
	for i, k := range want {
		if d.Lines[i].Kind != k {
			t.Errorf("line %d: %d, want %d", i, d.Lines[i].Kind, k)
		}
	}
	folds := DocFolds(d)
	wantFolds := []syntax.Fold{
		{Start: 0, End: 6, Kind: FoldSubtree, Level: 1},
		{Start: 0, End: 6, Kind: FoldBody, Level: 1},
		{Start: 1, End: 3, Kind: FoldBlock},
		{Start: 4, End: 6, Kind: FoldDrawer},
	}
	if !reflect.DeepEqual(folds, wantFolds) {
		t.Fatalf("folds %+v", folds)
	}
}

func TestFolds(t *testing.T) {
	folds := Folds(rowsOf(sample))
	has := func(f syntax.Fold) bool { return slices.Contains(folds, f) }
	for _, f := range []syntax.Fold{
		{Start: 2, End: 12, Kind: FoldSubtree, Level: 1},
		{Start: 2, End: 7, Kind: FoldBody, Level: 1},
		{Start: 4, End: 6, Kind: FoldDrawer},
		{Start: 8, End: 9, Kind: FoldSubtree, Level: 2},
		{Start: 10, End: 12, Kind: FoldSubtree, Level: 2},
	} {
		if !has(f) {
			t.Errorf("missing %+v", f)
		}
	}
	for i := 1; i < len(folds); i++ {
		if folds[i].Start < folds[i-1].Start {
			t.Fatalf("not sorted: %+v", folds)
		}
	}
}

func TestStartupFolds(t *testing.T) {
	rows := rowsOf("#+STARTUP: overview\n* a\nx\n:PROPERTIES:\n:A: 1\n:END:\n** b\ny\n* c\nz")
	got, asked := StartupFolds(rows, Folds(rows))
	if !asked {
		t.Fatal("overview: not asked")
	}
	want := []syntax.Fold{
		{Start: 1, End: 7, Kind: FoldSubtree, Level: 1},
		{Start: 3, End: 5, Kind: FoldDrawer},
		{Start: 8, End: 9, Kind: FoldSubtree, Level: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("overview: %+v", got)
	}
	rows[0] = []byte("#+STARTUP: content")
	got, _ = StartupFolds(rows, Folds(rows))
	for _, f := range got {
		if f.Kind == FoldSubtree {
			t.Fatalf("content folds a subtree: %+v", got)
		}
	}
	rows[0] = []byte("#+STARTUP: show2levels")
	got, _ = StartupFolds(rows, Folds(rows))
	if len(got) != 2 || got[1] != (syntax.Fold{Start: 6, End: 7, Kind: FoldSubtree, Level: 2}) {
		t.Fatalf("show2levels: %+v", got)
	}
	rows[0] = []byte("#+STARTUP: showeverything")
	if got, asked := StartupFolds(rows, Folds(rows)); got != nil || !asked {
		t.Fatalf("showeverything: %+v %v", got, asked)
	}
	rows[0] = []byte("#+STARTUP: indent")
	if got, asked := StartupFolds(rows, Folds(rows)); got != nil || asked {
		t.Fatalf("indent only: %+v %v", got, asked)
	}
	rows[0] = []byte("#+TITLE: none")
	if got, asked := StartupFolds(rows, Folds(rows)); got != nil || asked {
		t.Fatalf("default: %+v %v", got, asked)
	}
}

// fakeView keeps the folded ranges in a set.
type fakeView struct {
	folds  []syntax.Fold
	folded map[syntax.Fold]bool
	row    int
}

func (v *fakeView) Folds() []syntax.Fold        { return v.folds }
func (v *fakeView) IsFolded(f syntax.Fold) bool { return v.folded[f] }
func (v *fakeView) CursorRowIndex() int         { return v.row }
func (v *fakeView) ApplyFolds(fold, unfold []syntax.Fold) {
	for _, f := range unfold {
		delete(v.folded, f)
	}
	for _, f := range fold {
		v.folded[f] = true
	}
}

// hidden returns the rows the folded ranges hide.
func (v *fakeView) hidden() []int {
	var rows []int
	for r := 0; r < 100; r++ {
		for f := range v.folded {
			if f.Start < r && r <= f.End {
				rows = append(rows, r)
				break
			}
		}
	}
	return rows
}

func TestCycle(t *testing.T) {
	rows := rowsOf("* a\ntext\n:PROPERTIES:\n:A: 1\n:END:\n** b\nb text\n** c\nc text\n* d")
	v := &fakeView{folds: Folds(rows), folded: map[syntax.Fold]bool{}, row: 0}
	steps := []struct {
		state  string
		hidden []int
	}{
		{"FOLDED", []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{"CHILDREN", []int{3, 4, 6, 8}}, // the drawer and the children folded
		{"SUBTREE", []int{3, 4}},        // the drawer stays folded
		{"FOLDED", []int{1, 2, 3, 4, 5, 6, 7, 8}},
	}
	for i, s := range steps {
		if got := Cycle(v); got != s.state || !reflect.DeepEqual(v.hidden(), s.hidden) {
			t.Fatalf("step %d: %s %v, want %s %v", i, got, v.hidden(), s.state, s.hidden)
		}
	}
	v.row = 9 // "* d": nothing under it
	if got := Cycle(v); got != "" {
		t.Fatalf("empty: %q", got)
	}
}

func TestGlobalCycle(t *testing.T) {
	rows := rowsOf("* a\ntext\n** b\nb text\n* c\nc text")
	v := &fakeView{folds: Folds(rows), folded: map[syntax.Fold]bool{}}
	steps := []struct {
		state  string
		hidden []int
	}{
		{"OVERVIEW", []int{1, 2, 3, 5}},
		{"CONTENTS", []int{1, 3, 5}},
		{"SHOW ALL", nil},
		{"OVERVIEW", []int{1, 2, 3, 5}},
	}
	for i, s := range steps {
		if got := GlobalCycle(v); got != s.state || !reflect.DeepEqual(v.hidden(), s.hidden) {
			t.Fatalf("step %d: %s %v, want %s %v", i, got, v.hidden(), s.state, s.hidden)
		}
	}
}

func TestSpans(t *testing.T) {
	rows := rowsOf(sample)
	spans := Spans(Parse(rows), rows)
	at := func(row, col int) bool {
		for _, s := range spans {
			if s.Start.RowIndex == row && s.Start.ColIndex <= col && col < s.End.ColIndex {
				return true
			}
		}
		return false
	}
	for _, p := range [][2]int{{2, 2}, {2, 8}, {3, 0}, {3, 12}, {7, 6}, {7, 32}} {
		if !at(p[0], p[1]) {
			t.Errorf("no span at %v", p)
		}
	}
	for i := 1; i < len(spans); i++ {
		a, b := spans[i-1], spans[i]
		if b.Start.RowIndex < a.End.RowIndex || (b.Start.RowIndex == a.End.RowIndex && b.Start.ColIndex < a.End.ColIndex) {
			t.Fatalf("spans overlap or are not sorted: %+v %+v", a, b)
		}
	}
}

func TestEmphasis(t *testing.T) {
	row := []byte("a *b* c/d/ e =f*g= C++ x+y +s+.")
	c := &lineColors{keys: make([]string, len(row))}
	emphasis(c, row, 0, len(row))
	got := ""
	for i, k := range c.keys {
		if k != "" {
			got += string(row[i])
		}
	}
	if got != "*b*=f*g=+s+" {
		t.Fatalf("painted %q", got)
	}
}

func TestFoldsTrailingBlank(t *testing.T) {
	folds := Folds(rowsOf("* a\ntext\n\n* b\n\n"))
	want := []syntax.Fold{
		{Start: 0, End: 2, Kind: FoldSubtree, Level: 1},
		{Start: 0, End: 2, Kind: FoldBody, Level: 1},
	}
	if !reflect.DeepEqual(folds, want) {
		t.Fatalf("%+v", folds)
	}
}
