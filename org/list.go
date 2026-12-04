package org

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
)

// Plain lists: "- item", "+ item", "1. item", "1) item", with checkboxes
// "[ ]" "[X]" "[-]" and statistics cookies "[1/3]" "[33%]".

// Item is a list item.
type Item struct {
	Row    int
	Indent int // the column of the bullet (tabs of 8)

	Bullet    string // as written: "-", "+", "*", "1.", "1)"
	BulletCol int    // the byte column of the bullet
	TextCol   int    // the byte column after the bullet and its blank

	Checkbox byte // ' ', 'X' or '-'; 0 without a checkbox
	CheckCol int  // the byte column of "[" of the checkbox

	// End is the last row of the item: its text and its children.
	End int

	Parent int // the index of the parent item, -1 for an item of the top
}

// Errors of the list commands.
var (
	ErrNotItem    = errors.New("Not in a list item")
	ErrNoCheckbox = errors.New("The item has no checkbox")
)

// indentOf returns the indentation of row in columns (a tab to the next
// multiple of 8) and the byte column where its text begins.
func indentOf(row []byte) (cols, at int) {
	for at < len(row) {
		switch row[at] {
		case ' ':
			cols++
		case '\t':
			cols = (cols/8 + 1) * 8
		default:
			return cols, at
		}
		at++
	}
	return cols, at
}

func blank(row []byte) bool { return len(bytes.TrimSpace(row)) == 0 }

// Items returns the list items of the document, in order, with their ends
// and parents. An item ends before the first line that is not blank and is
// not indented more than its bullet, before two blank lines, and before a
// headline.
func Items(d *Doc, rows [][]byte) []Item {
	var items []Item
	for i, l := range d.Lines {
		if l.Kind != LineListItem {
			continue
		}
		row := rows[i]
		ind, at := indentOf(row)
		te := ListBullet(row)
		it := Item{Row: i, Indent: ind, BulletCol: at, TextCol: te, Parent: -1}
		it.Bullet = string(bytes.TrimRight(row[at:te], " \t"))
		if te+3 <= len(row) && row[te] == '[' && row[te+2] == ']' && bytes.IndexByte([]byte(" Xx-"), row[te+1]) >= 0 &&
			(te+3 == len(row) || row[te+3] == ' ') {
			it.Checkbox, it.CheckCol = row[te+1], te
			if it.Checkbox == 'x' {
				it.Checkbox = 'X'
			}
		}

		it.End = i
		blanks := 0
		for r := i + 1; r < len(rows); r++ {
			if d.Lines[r].Kind == LineHeadline {
				break
			}
			if blank(rows[r]) {
				blanks++
				if blanks == 2 {
					break
				}
				continue
			}
			if in, _ := indentOf(rows[r]); in <= ind {
				break
			}
			blanks = 0
			it.End = r
		}
		items = append(items, it)
	}
	// The parents: the nearest item before that contains the item.
	for i := range items {
		for j := i - 1; j >= 0; j-- {
			if items[j].End >= items[i].Row && items[j].Indent < items[i].Indent {
				items[i].Parent = j
				break
			}
		}
	}
	return items
}

// itemAt returns the index of the innermost item whose rows hold row.
func itemAt(items []Item, row int) int {
	at := -1
	for i, it := range items {
		if it.Row <= row && row <= it.End {
			at = i
		}
	}
	return at
}

// InList reports whether row is in a list item.
func InList(rows [][]byte, row int) bool {
	d := Parse(rows)
	return itemAt(Items(d, rows), row) >= 0
}

// siblings returns the indexes of the items of the list item i is in: the
// items of its parent, indentation and kind (ordered or not) that follow
// each other, with at most one blank line between one and the next.
func siblings(items []Item, rows [][]byte, i int) []int {
	// An ordered and an unordered list next to each other are two lists.
	same := func(j int) bool {
		return items[j].Parent == items[i].Parent && items[j].Indent == items[i].Indent &&
			ordered(items[j].Bullet) == ordered(items[i].Bullet)
	}
	follows := func(a, b int) bool { // b is the next item of the list after a
		blanks := 0
		for r := items[a].End + 1; r < items[b].Row; r++ {
			if !blank(rows[r]) {
				return false
			}
			blanks++
		}
		return blanks < 2
	}
	var group []int
	for j := range items {
		if same(j) {
			group = append(group, j)
		}
	}
	at := 0
	for k, j := range group {
		if j == i {
			at = k
		}
	}
	first, last := at, at
	for first > 0 && follows(group[first-1], group[first]) {
		first--
	}
	for last < len(group)-1 && follows(group[last], group[last+1]) {
		last++
	}
	return group[first : last+1]
}

func ordered(bullet string) bool {
	return len(bullet) > 1 && (bullet[len(bullet)-1] == '.' || bullet[len(bullet)-1] == ')')
}

// ---- Commands ----

// InsertItem puts a new item after the item the cursor's row is in (with
// its children), at its indentation, with its bullet (the next number for
// an ordered list), and a checkbox when the item has one or checkbox is set
// (M-RET, M-S-RET). The numbers of the list are made right.
func InsertItem(rows [][]byte, row int, checkbox bool) (Edit, error) {
	d := Parse(rows)
	items := Items(d, rows)
	i := itemAt(items, row)
	if i < 0 {
		return Edit{}, ErrNotItem
	}
	it := items[i]
	line := rows[it.Row]
	bullet := it.Bullet
	if ordered(bullet) {
		n, _ := strconv.Atoi(bullet[:len(bullet)-1])
		bullet = strconv.Itoa(n+1) + bullet[len(bullet)-1:]
	}
	text := append(append([]byte(nil), line[:it.BulletCol]...), bullet+" "...)
	if checkbox || it.Checkbox != 0 {
		text = append(text, "[ ] "...)
	}
	at := it.End + 1

	work := copyRows(rows, 0, len(rows))
	work = append(work[:at], append([][]byte{text}, work[at:]...)...)
	work = renumber(work)
	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = at, len(text)
	return e, nil
}

// ToggleCheckbox checks or unchecks the checkbox of the item the cursor's
// row is in (C-c C-c). The checkboxes of the items above it and the
// statistics cookies are made right.
func ToggleCheckbox(rows [][]byte, row, col int) (Edit, error) {
	d := Parse(rows)
	items := Items(d, rows)
	i := itemAt(items, row)
	if i < 0 {
		return Edit{}, ErrNotItem
	}
	it := items[i]
	if it.Checkbox == 0 {
		return Edit{}, ErrNoCheckbox
	}
	work := copyRows(rows, 0, len(rows))
	state := byte('X')
	if it.Checkbox == 'X' {
		state = ' '
	}
	work[it.Row][it.CheckCol+1] = state
	work = UpdateStatistics(work)
	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = row, col
	return e, nil
}

// RepairList makes the numbers of the ordered lists and the statistics
// right (C-c C-c on an item without a checkbox).
func RepairList(rows [][]byte, row, col int) (Edit, error) {
	work := UpdateStatistics(renumber(copyRows(rows, 0, len(rows))))
	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = row, col
	return e, nil
}

// ShiftItem indents (delta 1) or outdents (delta -1) the item the cursor's
// row is in, with its children when withChildren (M-Right / M-Left, with
// Shift). Indenting makes it a child of the item before it (its text is
// aligned with the text of that item); outdenting a sibling of its parent.
func ShiftItem(rows [][]byte, row, col, delta int, withChildren bool) (Edit, error) {
	d := Parse(rows)
	items := Items(d, rows)
	i := itemAt(items, row)
	if i < 0 {
		return Edit{}, ErrNotItem
	}
	it := items[i]

	var newIndent int
	if delta > 0 {
		prev := -1
		for _, j := range siblings(items, rows, i) {
			if j < i {
				prev = j
			}
		}
		if prev < 0 {
			return Edit{}, errors.New("Cannot indent the first item of a list")
		}
		p := items[prev]
		newIndent = p.Indent + (p.TextCol - p.BulletCol)
	} else {
		if it.Parent < 0 {
			return Edit{}, errors.New("Cannot outdent an item of the top of a list")
		}
		newIndent = items[it.Parent].Indent
	}
	shift := newIndent - it.Indent

	// The rows that move: the item's own, or with its children.
	last := it.End
	if !withChildren {
		last = it.Row
		for r := it.Row + 1; r <= it.End; r++ {
			if k := itemAt(items, r); k != i && items[k].Row == r {
				break // a child begins
			}
			last = r
		}
	}

	work := copyRows(rows, 0, len(rows))
	for r := it.Row; r <= last; r++ {
		if !blank(work[r]) {
			work[r] = reindent(work[r], shift)
		}
	}
	work = UpdateStatistics(renumber(work))
	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = row, max(col+shift, 0)
	return e, nil
}

// reindent adds shift columns of indentation to row (removes them when
// negative), written with spaces.
func reindent(row []byte, shift int) []byte {
	cols, at := indentOf(row)
	n := max(cols+shift, 0)
	return append(bytes.Repeat([]byte(" "), n), row[at:]...)
}

// MoveItem swaps the item the cursor's row is in, with its children, with
// the item before (delta -1) or after (delta 1) it in its list (M-Up,
// M-Down).
func MoveItem(rows [][]byte, row, col, delta int) (Edit, error) {
	d := Parse(rows)
	items := Items(d, rows)
	i := itemAt(items, row)
	if i < 0 {
		return Edit{}, ErrNotItem
	}
	sib := siblings(items, rows, i)
	pos := -1
	for k, j := range sib {
		if j == i {
			pos = k
		}
	}
	other := pos + delta
	if other < 0 || other >= len(sib) {
		return Edit{}, errors.New("Cannot move past the ends of the list")
	}
	a, b := items[sib[min(pos, other)]], items[sib[max(pos, other)]]
	a.End = b.Row - 1 // with the blank line before b
	na, nb := a.End-a.Row+1, b.End-b.Row+1
	work := copyRows(rows, 0, len(rows))
	block := append(copyRows(rows, b.Row, b.End+1), copyRows(rows, a.Row, a.End+1)...)
	copy(work[a.Row:], block)
	work = UpdateStatistics(renumber(work))
	e := diffEdit(rows, work)
	if delta < 0 {
		e.CursorRow = row - na
	} else {
		e.CursorRow = row + nb
	}
	e.CursorCol = col
	e.Moves = append(e.Moves, Move{From: b.Row, To: a.Row, Count: nb}, Move{From: a.Row, To: a.Row + nb, Count: na})
	return e, nil
}

// renumber makes the numbers of every ordered list consecutive, from the
// number of its first item.
func renumber(rows [][]byte) [][]byte {
	d := Parse(rows)
	items := Items(d, rows)
	done := map[int]bool{}
	for i := range items {
		if done[i] || !ordered(items[i].Bullet) {
			continue
		}
		sib := siblings(items, rows, i)
		n, _ := strconv.Atoi(items[sib[0]].Bullet[:len(items[sib[0]].Bullet)-1])
		for k, j := range sib {
			done[j] = true
			it := items[j]
			if !ordered(it.Bullet) {
				continue
			}
			want := strconv.Itoa(n+k) + it.Bullet[len(it.Bullet)-1:]
			if want != it.Bullet {
				row := rows[it.Row]
				rows[it.Row] = append(append(append([]byte(nil), row[:it.BulletCol]...), want...), row[it.BulletCol+len(it.Bullet):]...)
			}
		}
	}
	return rows
}

// ---- Statistics ----

var cookieRe = regexp.MustCompile(`\[(\d*)/(\d*)\]|\[(\d*)%\]`)

// UpdateStatistics makes right, in rows:
//
//   - the checkbox of an item whose children have checkboxes: [X] when all
//     of them are checked, [ ] when none is, [-] else;
//   - the cookies "[n/m]" and "[n%]" of an item: its children's checkboxes;
//   - the cookies of a headline: the checkboxes of the items of the top of
//     the lists of its text, or, without them, its child headlines that
//     have a TODO keyword (done / all).
func UpdateStatistics(rows [][]byte) [][]byte {
	d := Parse(rows)
	items := Items(d, rows)

	// The items, the deepest first: a parent sees its children done.
	for i := len(items) - 1; i >= 0; i-- {
		var checked, total int
		partial := false
		for j := i + 1; j < len(items) && items[j].Row <= items[i].End; j++ {
			if items[j].Parent != i || items[j].Checkbox == 0 {
				continue
			}
			total++
			state := rows[items[j].Row][items[j].CheckCol+1]
			switch state {
			case 'X', 'x':
				checked++
			case '-':
				partial = true
			}
		}
		if total == 0 {
			continue
		}
		it := items[i]
		if it.Checkbox != 0 {
			state := byte('-')
			switch {
			case checked == total:
				state = 'X'
			case checked == 0 && !partial:
				state = ' '
			}
			rows[it.Row][it.CheckCol+1] = state
		}
		rows[it.Row] = setCookies(rows[it.Row], it.TextCol, checked, total)
	}

	// The headlines.
	for k, h := range d.Headlines {
		bodyEnd := h.End
		if k+1 < len(d.Headlines) && d.Headlines[k+1].Row <= h.End {
			bodyEnd = d.Headlines[k+1].Row - 1
		}
		var checked, total int
		for _, it := range items {
			if it.Row > h.Row && it.Row <= bodyEnd && it.Parent < 0 && it.Checkbox != 0 {
				total++
				if rows[it.Row][it.CheckCol+1] == 'X' || rows[it.Row][it.CheckCol+1] == 'x' {
					checked++
				}
			}
		}
		if total == 0 {
			for _, c := range d.Headlines[k+1:] {
				if c.Row > h.End {
					break
				}
				if c.Level != h.Level+1 || c.Keyword == "" {
					continue
				}
				total++
				if c.Done {
					checked++
				}
			}
		}
		rows[h.Row] = setCookies(rows[h.Row], h.TitleStart, checked, total)
	}
	return rows
}

// setCookies writes checked of total into the cookies of row from col on.
func setCookies(row []byte, col, checked, total int) []byte {
	if col > len(row) || !cookieRe.Match(row[col:]) {
		return row
	}
	tail := cookieRe.ReplaceAllFunc(row[col:], func(m []byte) []byte {
		if bytes.HasSuffix(m, []byte("%]")) {
			pct := 0
			if total > 0 {
				pct = checked * 100 / total
			}
			return []byte("[" + strconv.Itoa(pct) + "%]")
		}
		return []byte("[" + strconv.Itoa(checked) + "/" + strconv.Itoa(total) + "]")
	})
	return append(append([]byte(nil), row[:col]...), tail...)
}

// diffEdit returns the Edit that turns rows into work: the rows between the
// first and the last row that differ. The rows before and after them, in
// the replaced range too, are moves to themselves (their folds stay).
func diffEdit(rows, work [][]byte) Edit {
	pre := 0
	for pre < len(rows) && pre < len(work) && bytes.Equal(rows[pre], work[pre]) {
		pre++
	}
	suf := 0
	for suf < len(rows)-pre && suf < len(work)-pre && bytes.Equal(rows[len(rows)-1-suf], work[len(work)-1-suf]) {
		suf++
	}
	e := Edit{Start: pre, End: len(rows) - suf, Rows: work[pre : len(work)-suf]}
	if len(rows) == len(work) {
		// Rewritten in place: every row stays where it is.
		e.Moves = []Move{{From: e.Start, To: e.Start, Count: e.End - e.Start}}
	}
	return e
}
