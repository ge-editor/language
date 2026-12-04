package org

import (
	"bytes"
	"errors"
	"strings"

	"github.com/ge-editor/utils"
)

// The commands of the headlines. They work on the rows of a document and
// return an Edit, which the editor applies (one undo step); they change
// nothing themselves.

// Edit is a change of a document: the rows [Start, End) are replaced with
// Rows, and the cursor goes to (CursorRow, CursorCol).
type Edit struct {
	Start, End int
	Rows       [][]byte

	CursorRow, CursorCol int

	// Moves are the blocks of rows that the edit moves (or rewrites in
	// place) as they are: a range folded in them is folded again where
	// they are now.
	Moves []Move
}

// Move is a block of Count rows that was at From and is at To after an
// Edit.
type Move struct{ From, To, Count int }

// Errors of the commands, for the echo area.
var (
	ErrNotHeadline   = errors.New("Not on a headline")
	ErrNoHeadline    = errors.New("Before the first headline")
	ErrPromoteTop    = errors.New("Cannot promote to level 0")
	ErrMoveLimit     = errors.New("Cannot move past superior level or buffer limit")
	ErrNoNextHeading = errors.New("No following heading")
	ErrNoPrevHeading = errors.New("No previous heading")
	ErrNoNextSame    = errors.New("No following same-level heading")
	ErrNoPrevSame    = errors.New("No previous same-level heading")
	ErrTopLevel      = errors.New("Already at top level of the outline")
)

// TagsColumn is the column the tags of a headline end at (Org's
// org-tags-column, -77): they are aligned to the right there, or put one
// space after the title when it is longer.
const TagsColumn = 77

// headlineOn returns the headline on row, if row is one.
func headlineOn(d *Doc, row int) (Headline, int, bool) {
	if row < 0 || row >= len(d.Lines) || d.Lines[row].Kind != LineHeadline {
		return Headline{}, -1, false
	}
	i := d.Lines[row].Headline
	return d.Headlines[i], i, true
}

// headlineOf returns the headline whose entry row is in: the last headline
// at or before row.
func headlineOf(d *Doc, row int) (Headline, int, bool) {
	for i := len(d.Headlines) - 1; i >= 0; i-- {
		if d.Headlines[i].Row <= row {
			return d.Headlines[i], i, true
		}
	}
	return Headline{}, -1, false
}

// copyRows returns a copy of rows[from:to], every row copied: the rows of
// an edit must not share memory with the buffer.
func copyRows(rows [][]byte, from, to int) [][]byte {
	out := make([][]byte, 0, to-from)
	for _, r := range rows[from:to] {
		out = append(out, append([]byte(nil), r...))
	}
	return out
}

// setLevel returns row, a headline of level, with level stars.
func setLevel(row []byte, level, newLevel int) []byte {
	out := append(bytes.Repeat([]byte("*"), newLevel), row[level:]...)
	return out
}

// ---- Structure ----

// PromoteHeadline makes the headline on row one level higher (M-Left); the
// headlines under it stay as they are.
func PromoteHeadline(rows [][]byte, row, col int) (Edit, error) {
	return changeLevel(rows, row, col, -1, false)
}

// DemoteHeadline makes the headline on row one level lower (M-Right).
func DemoteHeadline(rows [][]byte, row, col int) (Edit, error) {
	return changeLevel(rows, row, col, +1, false)
}

// PromoteSubtree makes the headline on row and every headline under it one
// level higher (M-S-Left).
func PromoteSubtree(rows [][]byte, row, col int) (Edit, error) {
	return changeLevel(rows, row, col, -1, true)
}

// DemoteSubtree makes the headline on row and every headline under it one
// level lower (M-S-Right).
func DemoteSubtree(rows [][]byte, row, col int) (Edit, error) {
	return changeLevel(rows, row, col, +1, true)
}

func changeLevel(rows [][]byte, row, col, delta int, subtree bool) (Edit, error) {
	d := Parse(rows)
	h, i, ok := headlineOn(d, row)
	if !ok {
		return Edit{}, ErrNotHeadline
	}
	end := h.Row + 1
	if subtree {
		end = h.End + 1
	}
	out := copyRows(rows, h.Row, end)
	for _, x := range d.Headlines[i:] {
		if x.Row >= end {
			break
		}
		if x.Level+delta < 1 {
			return Edit{}, ErrPromoteTop
		}
		out[x.Row-h.Row] = setLevel(out[x.Row-h.Row], x.Level, x.Level+delta)
	}
	return Edit{
		Start: h.Row, End: end, Rows: out,
		CursorRow: row, CursorCol: max(col+delta, 0),
		Moves: []Move{{From: h.Row, To: h.Row, Count: end - h.Row}},
	}, nil
}

// MoveSubtreeUp swaps the subtree of the headline on row with the subtree
// of its previous sibling (M-Up).
func MoveSubtreeUp(rows [][]byte, row, col int) (Edit, error) {
	d := Parse(rows)
	h, i, ok := headlineOn(d, row)
	if !ok {
		return Edit{}, ErrNotHeadline
	}
	prev, ok := prevSibling(d, i)
	if !ok {
		return Edit{}, ErrMoveLimit
	}
	return swap(rows, prev, h, h, col), nil
}

// MoveSubtreeDown swaps the subtree of the headline on row with the subtree
// of its next sibling (M-Down).
func MoveSubtreeDown(rows [][]byte, row, col int) (Edit, error) {
	d := Parse(rows)
	h, i, ok := headlineOn(d, row)
	if !ok {
		return Edit{}, ErrNotHeadline
	}
	next, ok := nextSibling(d, i)
	if !ok {
		return Edit{}, ErrMoveLimit
	}
	return swap(rows, h, next, h, col), nil
}

// swap puts the subtree of b (which follows a) before the subtree of a; the
// cursor follows moving on column col.
func swap(rows [][]byte, a, b, moving Headline, col int) Edit {
	na, nb := a.End-a.Row+1, b.End-b.Row+1
	out := copyRows(rows, b.Row, b.End+1)
	out = append(out, copyRows(rows, a.Row, a.End+1)...)
	e := Edit{
		Start: a.Row, End: b.End + 1, Rows: out,
		Moves:     []Move{{From: b.Row, To: a.Row, Count: nb}, {From: a.Row, To: a.Row + nb, Count: na}},
		CursorCol: col,
	}
	if moving.Row == a.Row {
		e.CursorRow = a.Row + nb
	} else {
		e.CursorRow = a.Row
	}
	return e
}

// prevSibling returns the headline of the same level before headline i,
// under the same parent.
func prevSibling(d *Doc, i int) (Headline, bool) {
	h := d.Headlines[i]
	for j := i - 1; j >= 0; j-- {
		x := d.Headlines[j]
		if x.Level < h.Level {
			return Headline{}, false
		}
		if x.Level == h.Level {
			return x, true
		}
	}
	return Headline{}, false
}

// nextSibling returns the headline of the same level after the subtree of
// headline i, under the same parent.
func nextSibling(d *Doc, i int) (Headline, bool) {
	h := d.Headlines[i]
	for _, x := range d.Headlines[i+1:] {
		if x.Row <= h.End {
			continue
		}
		if x.Level == h.Level {
			return x, true
		}
		return Headline{}, false
	}
	return Headline{}, false
}

// InsertHeading puts a new headline after the subtree of the headline of
// the entry row is in, at its level (M-RET); before the first headline, a
// headline of level 1 after row. The cursor goes after its stars.
func InsertHeading(rows [][]byte, row int) Edit {
	d := Parse(rows)
	level, at := 1, row+1
	if h, _, ok := headlineOf(d, row); ok {
		level, at = h.Level, h.End+1
	}
	stars := append(bytes.Repeat([]byte("*"), level), ' ')
	return Edit{Start: at, End: at, Rows: [][]byte{stars}, CursorRow: at, CursorCol: len(stars)}
}

// InsertTodoHeading is InsertHeading with the first TODO keyword
// (M-S-RET).
func InsertTodoHeading(rows [][]byte, row int) Edit {
	e := InsertHeading(rows, row)
	kw := Parse(rows).Todo[0] + " "
	e.Rows[0] = append(e.Rows[0], kw...)
	e.CursorCol += len(kw)
	return e
}

// ---- Navigation ----
// The functions return the row to go to.

// NextHeading returns the row of the next headline after row (C-c C-n);
// visible tells which rows are shown: a hidden headline is passed over.
func NextHeading(rows [][]byte, row int, visible func(int) bool) (int, error) {
	d := Parse(rows)
	for _, h := range d.Headlines {
		if h.Row > row && visible(h.Row) {
			return h.Row, nil
		}
	}
	return row, ErrNoNextHeading
}

// PrevHeading returns the row of the headline before row (C-c C-p): the
// headline of the entry when row is in its text.
func PrevHeading(rows [][]byte, row int, visible func(int) bool) (int, error) {
	d := Parse(rows)
	for i := len(d.Headlines) - 1; i >= 0; i-- {
		if h := d.Headlines[i]; h.Row < row && visible(h.Row) {
			return h.Row, nil
		}
	}
	return row, ErrNoPrevHeading
}

// ForwardSameLevel returns the row of the next sibling of the headline of
// the entry row is in (C-c C-f).
func ForwardSameLevel(rows [][]byte, row int) (int, error) {
	d := Parse(rows)
	_, i, ok := headlineOf(d, row)
	if !ok {
		return row, ErrNoHeadline
	}
	if x, ok := nextSibling(d, i); ok {
		return x.Row, nil
	}
	return row, ErrNoNextSame
}

// BackwardSameLevel returns the row of the previous sibling of the
// headline of the entry row is in (C-c C-b); in the text of an entry, its
// own headline.
func BackwardSameLevel(rows [][]byte, row int) (int, error) {
	d := Parse(rows)
	h, i, ok := headlineOf(d, row)
	if !ok {
		return row, ErrNoHeadline
	}
	if h.Row < row {
		return h.Row, nil
	}
	if x, ok := prevSibling(d, i); ok {
		return x.Row, nil
	}
	return row, ErrNoPrevSame
}

// UpHeading returns the row of the parent of the headline of the entry row
// is in (C-c C-u); in the text of an entry, its own headline.
func UpHeading(rows [][]byte, row int) (int, error) {
	d := Parse(rows)
	h, i, ok := headlineOf(d, row)
	if !ok {
		return row, ErrNoHeadline
	}
	if h.Row < row {
		return h.Row, nil
	}
	for j := i - 1; j >= 0; j-- {
		if d.Headlines[j].Level < h.Level {
			return d.Headlines[j].Row, nil
		}
	}
	return row, ErrTopLevel
}

// ---- TODO, priority, tags ----

// headlineParts are the parts a headline row is made of again.
type headlineParts struct {
	level    int
	keyword  string
	priority byte
	title    []byte
	tags     []string
}

func partsOf(h Headline, row []byte) headlineParts {
	return headlineParts{
		level:    h.Level,
		keyword:  h.Keyword,
		priority: h.Priority,
		title:    append([]byte(nil), row[h.TitleStart:h.TitleEnd]...),
		tags:     append([]string(nil), h.Tags...),
	}
}

// row writes the headline: "** TODO [#A] Title", then the tags aligned to
// TagsColumn (display width). titleCol is where the title is.
func (p headlineParts) row() (out []byte, titleCol int) {
	var b bytes.Buffer
	b.Write(bytes.Repeat([]byte("*"), p.level))
	if p.keyword != "" {
		b.WriteString(" " + p.keyword)
	}
	if p.priority != 0 {
		b.WriteString(" [#" + string(p.priority) + "]")
	}
	b.WriteByte(' ')
	titleCol = b.Len()
	b.Write(p.title)
	if len(p.tags) > 0 {
		tags := ":" + strings.Join(p.tags, ":") + ":"
		pad := TagsColumn - utils.WidthOnScreen(b.Bytes()) - utils.WidthOnScreen([]byte(tags))
		b.Write(bytes.Repeat([]byte(" "), max(pad, 1)))
		b.WriteString(tags)
	}
	if len(p.title) == 0 && len(p.tags) == 0 && p.keyword == "" && p.priority == 0 {
		return b.Bytes(), titleCol // "* ": still a headline
	}
	if len(p.title) == 0 && len(p.tags) == 0 {
		return bytes.TrimRight(b.Bytes(), " "), titleCol
	}
	return b.Bytes(), titleCol
}

// rewriteHeadline returns the Edit that writes the headline on row with
// the parts change makes; the cursor stays in the title, at the same place
// in it, or on the same column before it.
func rewriteHeadline(rows [][]byte, row, col int, change func(*headlineParts)) (Edit, error) {
	d := Parse(rows)
	h, _, ok := headlineOn(d, row)
	if !ok {
		return Edit{}, ErrNotHeadline
	}
	p := partsOf(h, rows[row])
	change(&p)
	out, newTitle := p.row()

	cursor := min(col, len(out))
	if col >= h.TitleStart {
		cursor = min(newTitle+min(col-h.TitleStart, len(p.title)), len(out))
	}
	return Edit{
		Start: row, End: row + 1, Rows: [][]byte{out},
		CursorRow: row, CursorCol: cursor,
		Moves: []Move{{From: row, To: row, Count: 1}},
	}, nil
}

// CycleTodo sets the next TODO keyword of the headline on row (C-c C-t):
// none, the TODO keywords, the done keywords, none again. The statistics
// cookies of the headline above ("[1/3]") are made right.
func CycleTodo(rows [][]byte, row, col int) (Edit, error) {
	d := Parse(rows)
	seq := append(append([]string(nil), d.Todo...), d.Done...)
	e, err := rewriteHeadline(rows, row, col, func(p *headlineParts) {
		next := 0
		for i, k := range seq {
			if k == p.keyword {
				next = i + 1
				break
			}
		}
		p.keyword = ""
		if next < len(seq) {
			p.keyword = seq[next]
		}
	})
	if err != nil {
		return e, err
	}
	return withStatistics(rows, e), nil
}

// withStatistics adds to e the changes of the statistics cookies it makes
// necessary (UpdateStatistics). e must keep the number of rows.
func withStatistics(rows [][]byte, e Edit) Edit {
	work := copyRows(rows, 0, len(rows))
	work = append(append(work[:e.Start:e.Start], e.Rows...), work[e.End:]...)
	out := diffEdit(rows, UpdateStatistics(work))
	out.CursorRow, out.CursorCol = e.CursorRow, e.CursorCol
	return out
}

// The priorities: A (highest) to C, B when a headline has none.
const (
	PriorityHighest = 'A'
	PriorityLowest  = 'C'
	PriorityDefault = 'B'
)

// SetPriority sets the priority of the headline on row; 0 removes it.
func SetPriority(rows [][]byte, row, col int, priority byte) (Edit, error) {
	return rewriteHeadline(rows, row, col, func(p *headlineParts) { p.priority = priority })
}

// PriorityUp raises the priority of the headline on row (S-Up): none
// becomes B, then A; above A it is removed.
func PriorityUp(rows [][]byte, row, col int) (Edit, error) {
	return rewriteHeadline(rows, row, col, func(p *headlineParts) {
		switch {
		case p.priority == 0:
			p.priority = PriorityDefault
		case p.priority <= PriorityHighest:
			p.priority = 0
		default:
			p.priority--
		}
	})
}

// PriorityDown lowers the priority of the headline on row (S-Down): none
// becomes B, then C; below C it is removed.
func PriorityDown(rows [][]byte, row, col int) (Edit, error) {
	return rewriteHeadline(rows, row, col, func(p *headlineParts) {
		switch {
		case p.priority == 0:
			p.priority = PriorityDefault
		case p.priority >= PriorityLowest:
			p.priority = 0
		default:
			p.priority++
		}
	})
}

// HeadlineTags returns the tags of the headline on row.
func HeadlineTags(rows [][]byte, row int) ([]string, error) {
	h, _, ok := headlineOn(Parse(rows), row)
	if !ok {
		return nil, ErrNotHeadline
	}
	return h.Tags, nil
}

// AllTags returns the tags used in the document, each once, in the order
// they first appear.
func AllTags(rows [][]byte) []string {
	var out []string
	seen := map[string]bool{}
	for _, h := range Parse(rows).Headlines {
		for _, t := range h.Tags {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// ParseTags reads the tags a user typed: separated by ':', blanks or ','.
// It returns an error for a tag with a character a tag cannot have.
func ParseTags(s string) ([]string, error) {
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return r == ':' || r == ' ' || r == '\t' || r == ',' }) {
		if !isTagName(t) {
			return nil, errors.New("A tag is made of letters, digits, _ @ # %: " + t)
		}
		out = append(out, t)
	}
	return out, nil
}

// SetTags sets the tags of the headline on row (C-c C-q), aligned.
func SetTags(rows [][]byte, row, col int, tags []string) (Edit, error) {
	return rewriteHeadline(rows, row, col, func(p *headlineParts) { p.tags = tags })
}
