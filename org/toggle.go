package org

import "errors"

// The parts of a row that [F4] cycles in an Org buffer: the TODO keyword of
// a headline, its priority cookie and the checkbox of a list item. The
// editor finds the part at the cursor with ToggleAt, shows the range of
// ToggleRange, and changes it with StepToggle and DeleteToggle; each
// returns an Edit, as the other commands do.

// PartKind is the kind of a part that [F4] cycles.
type PartKind int

const (
	PartNone     PartKind = iota
	PartTodo              // the TODO keyword of a headline (none too)
	PartPriority          // the priority cookie "[#A]" of a headline
	PartCheckbox          // the checkbox "[ ]" of a list item
)

// ErrToggleComputed is the error of a checkbox whose state is made from the
// checkboxes of its children: it cannot be set by hand.
var ErrToggleComputed = errors.New("The checkbox is made from the checkboxes of its children")

// ToggleAt returns the part of row that col is on, if it is one [F4]
// cycles:
//
//   - the stars of a headline (the blank after them too) or its TODO
//     keyword (the column right after it too): PartTodo;
//   - the priority cookie of a headline: PartPriority;
//   - the checkbox of a list item: PartCheckbox.
//
// The title of a headline and the text of an item are not parts: there
// [F4] changes the case of a word.
func ToggleAt(rows [][]byte, row, col int) (PartKind, bool) {
	if row < 0 || row >= len(rows) || col < 0 {
		return PartNone, false
	}
	d := Parse(rows)
	if h, _, ok := headlineOn(d, row); ok {
		switch {
		case col <= h.Level:
			return PartTodo, true
		case h.KeywordCol >= 0 && col >= h.KeywordCol && col <= h.KeywordCol+len(h.Keyword):
			return PartTodo, true
		case h.PriorityCol >= 0 && col >= h.PriorityCol && col < h.PriorityCol+4:
			return PartPriority, true
		}
		return PartNone, false
	}
	if d.Lines[row].Kind != LineListItem {
		return PartNone, false
	}
	items := Items(d, rows)
	for _, it := range items {
		if it.Row == row && it.Checkbox != 0 && col >= it.CheckCol && col < it.CheckCol+3 {
			return PartCheckbox, true
		}
	}
	return PartNone, false
}

// ToggleRange returns the byte columns [start, end) of the part of the kind
// on row, to be shown. A headline without a TODO keyword shows its stars.
// ok is false when row has no such part (any more).
func ToggleRange(rows [][]byte, row int, kind PartKind) (start, end int, ok bool) {
	if row < 0 || row >= len(rows) {
		return 0, 0, false
	}
	d := Parse(rows)
	switch kind {
	case PartTodo:
		h, _, ok := headlineOn(d, row)
		if !ok {
			return 0, 0, false
		}
		if h.Keyword == "" {
			return 0, h.Level, true
		}
		return h.KeywordCol, h.KeywordCol + len(h.Keyword), true
	case PartPriority:
		h, _, ok := headlineOn(d, row)
		if !ok || h.PriorityCol < 0 {
			return 0, 0, false
		}
		return h.PriorityCol, h.PriorityCol + 4, true
	case PartCheckbox:
		if it, ok := checkboxItem(d, rows, row); ok {
			return it.CheckCol, it.CheckCol + 3, true
		}
	}
	return 0, 0, false
}

// ToggleLabel is the text that tells the state of the part, for the echo
// area: the keyword ("(none)" without one), "[#A]", "[X]".
func ToggleLabel(rows [][]byte, row int, kind PartKind) string {
	if kind == PartTodo {
		h, _, ok := headlineOn(Parse(rows), row)
		switch {
		case !ok:
			return ""
		case h.Keyword == "":
			return "(none)"
		}
		return h.Keyword
	}
	start, end, ok := ToggleRange(rows, row, kind)
	if !ok {
		return ""
	}
	return string(rows[row][start:end])
}

// StepToggle changes the part of the kind on row to the next state, dir
// +1, or the one before, dir -1:
//
//   - TODO keyword: none, the TODO keywords, the done keywords, none again
//     (#+TODO:); the statistics cookies above are made right;
//   - priority: A, B, C, A again (removing it is DeleteToggle);
//   - checkbox: [ ] and [X]; the checkboxes and the statistics above are
//     made right.
//
// The cursor goes to the beginning of the part.
func StepToggle(rows [][]byte, row int, kind PartKind, dir int) (Edit, error) {
	var e Edit
	var err error
	switch kind {
	case PartTodo:
		d := Parse(rows)
		seq := append(append([]string{""}, d.Todo...), d.Done...)
		e, err = rewriteHeadline(rows, row, 0, func(p *headlineParts) {
			at := 0
			for i, k := range seq {
				if k == p.keyword {
					at = i
					break
				}
			}
			p.keyword = seq[wrap(at+dir, len(seq))]
		})
		if err != nil {
			return e, err
		}
		e = withStatistics(rows, e)
	case PartPriority:
		e, err = rewriteHeadline(rows, row, 0, func(p *headlineParts) {
			n := int(PriorityLowest - PriorityHighest + 1)
			at := 0
			if p.priority >= PriorityHighest && p.priority <= PriorityLowest {
				at = int(p.priority-PriorityHighest) + dir
			}
			p.priority = byte(PriorityHighest + wrap(at, n))
		})
		if err != nil {
			return e, err
		}
	case PartCheckbox:
		d := Parse(rows)
		it, ok := checkboxItem(d, rows, row)
		if !ok {
			return Edit{}, ErrNoCheckbox
		}
		work := copyRows(rows, 0, len(rows))
		state := byte('X')
		if it.Checkbox == 'X' {
			state = ' '
		}
		work[row][it.CheckCol+1] = state
		work = UpdateStatistics(work)
		if work[row][it.CheckCol+1] == it.Checkbox {
			return Edit{}, ErrToggleComputed
		}
		e = diffEdit(rows, work)
	default:
		return Edit{}, ErrNotHeadline
	}
	return toggleCursor(rows, e, row, kind), nil
}

// DeleteToggle removes the part of the kind on row: the TODO keyword, the
// priority cookie, the checkbox (with the blank after it). The statistics
// cookies above are made right.
func DeleteToggle(rows [][]byte, row int, kind PartKind) (Edit, error) {
	var e Edit
	var err error
	switch kind {
	case PartTodo:
		e, err = rewriteHeadline(rows, row, 0, func(p *headlineParts) { p.keyword = "" })
		if err != nil {
			return e, err
		}
		e = withStatistics(rows, e)
	case PartPriority:
		e, err = rewriteHeadline(rows, row, 0, func(p *headlineParts) { p.priority = 0 })
		if err != nil {
			return e, err
		}
	case PartCheckbox:
		d := Parse(rows)
		it, ok := checkboxItem(d, rows, row)
		if !ok {
			return Edit{}, ErrNoCheckbox
		}
		work := copyRows(rows, 0, len(rows))
		r := work[row]
		end := it.CheckCol + 3
		if end < len(r) && r[end] == ' ' {
			end++
		}
		work[row] = append(r[:it.CheckCol:it.CheckCol], r[end:]...)
		e = diffEdit(rows, UpdateStatistics(work))
		e.CursorRow, e.CursorCol = row, it.CheckCol
		return e, nil
	default:
		return Edit{}, ErrNotHeadline
	}
	return toggleCursor(rows, e, row, kind), nil
}

// toggleCursor puts the cursor of e at the beginning of the part, in the
// rows as e makes them.
func toggleCursor(rows [][]byte, e Edit, row int, kind PartKind) Edit {
	e.CursorRow, e.CursorCol = row, 0
	work := append(append(copyRows(rows, 0, e.Start), e.Rows...), rows[e.End:]...)
	if start, _, ok := ToggleRange(work, row, kind); ok {
		e.CursorCol = start
	}
	return e
}

// checkboxItem returns the list item that begins on row, if it has a
// checkbox.
func checkboxItem(d *Doc, rows [][]byte, row int) (Item, bool) {
	if row < 0 || row >= len(d.Lines) || d.Lines[row].Kind != LineListItem {
		return Item{}, false
	}
	for _, it := range Items(d, rows) {
		if it.Row == row && it.Checkbox != 0 {
			return it, true
		}
	}
	return Item{}, false
}

// wrap returns i in [0, n), counting around.
func wrap(i, n int) int {
	return ((i % n) + n) % n
}
