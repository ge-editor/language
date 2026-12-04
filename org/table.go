package org

import (
	"bytes"
	"errors"
	"regexp"
	"strings"

	"github.com/ge-editor/utils"
)

// Tables: "| a | b |" rows and "|---+---|" rules. The commands align the
// whole table (the widths are display widths: a CJK character takes two
// columns) and move between the cells.

// ErrNotTable: a table command off a table.
var ErrNotTable = errors.New("Not in a table")

// IsTableRow reports whether row is a row or a rule of a table.
func IsTableRow(row []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(row, " \t"), []byte("|"))
}

// tableRange returns the rows [start, end) of the table row is in.
func tableRange(rows [][]byte, row int) (start, end int, ok bool) {
	if row < 0 || row >= len(rows) || !IsTableRow(rows[row]) {
		return 0, 0, false
	}
	start, end = row, row+1
	for start > 0 && IsTableRow(rows[start-1]) {
		start--
	}
	for end < len(rows) && IsTableRow(rows[end]) {
		end++
	}
	return start, end, true
}

// isRule reports whether a table row (without its indentation) is a rule:
// "|-".
func isRule(t []byte) bool {
	return bytes.HasPrefix(t, []byte("|-"))
}

// cells splits a table row (without its indentation) into its cells,
// trimmed.
func cells(t []byte) []string {
	s := strings.TrimPrefix(string(t), "|")
	s = strings.TrimRight(s, " \t")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

var numberRe = regexp.MustCompile(`^[-+]?(\d[\d,]*(\.\d*)?|\.\d+)([eE][-+]?\d+)?%?$`)

// cellOf returns the cell of a table row that col is in (0 for the first),
// -1 before the first "|".
func cellOf(row []byte, col int) int {
	n := -1
	for i := 0; i < len(row) && i < col; i++ {
		if row[i] == '|' {
			n++
		}
	}
	return n
}

// alignTable writes the rows [start, end) of a table aligned: every cell of
// a column as wide as the widest, numbers on the right when most of the
// column is numbers, a rule across all the columns. extra columns are added
// to every row (for a new cell).
func alignTable(rows [][]byte, start, end int) [][]byte {
	_, at := indentOf(rows[start])
	indent := string(rows[start][:at])

	var table [][]string // nil for a rule
	ncols := 0
	for _, r := range rows[start:end] {
		t := bytes.TrimLeft(r, " \t")
		if isRule(t) {
			table = append(table, nil)
			continue
		}
		c := cells(t)
		table = append(table, c)
		ncols = max(ncols, len(c))
	}
	ncols = max(ncols, 1)

	width := make([]int, ncols)
	numbers := make([]int, ncols)
	filled := make([]int, ncols)
	for _, c := range table {
		for i, s := range c {
			width[i] = max(width[i], utils.WidthOnScreen([]byte(s)))
			if s != "" {
				filled[i]++
				if numberRe.MatchString(s) {
					numbers[i]++
				}
			}
		}
	}

	out := make([][]byte, 0, end-start)
	for _, c := range table {
		var b strings.Builder
		b.WriteString(indent)
		if c == nil {
			b.WriteString("|")
			for i := range width {
				if i > 0 {
					b.WriteString("+")
				}
				b.WriteString(strings.Repeat("-", width[i]+2))
			}
			b.WriteString("|")
			out = append(out, []byte(b.String()))
			continue
		}
		b.WriteString("|")
		for i := range width {
			s := ""
			if i < len(c) {
				s = c[i]
			}
			pad := strings.Repeat(" ", width[i]-utils.WidthOnScreen([]byte(s)))
			if numbers[i]*2 > filled[i] && filled[i] > 0 {
				b.WriteString(" " + pad + s + " |")
			} else {
				b.WriteString(" " + s + pad + " |")
			}
		}
		out = append(out, []byte(b.String()))
	}
	return out
}

// cellStart returns the byte columns of the text of cell n of a table row:
// where it begins and where it ends. An empty cell begins after "| ".
func cellStart(row []byte, n int) (start, end int) {
	bar := -1
	for i, b := range row {
		if b != '|' {
			continue
		}
		bar++
		if bar != n {
			continue
		}
		j := i + 1
		for j < len(row) && row[j] == ' ' {
			j++
		}
		if j >= len(row) || row[j] == '|' {
			start = min(i+2, j) // empty
			return start, start
		}
		start, end = j, j
		for k := j; k < len(row) && row[k] != '|'; k++ {
			if row[k] != ' ' {
				end = k + 1
			}
		}
		return start, end
	}
	return len(row), len(row)
}

// cellTarget is where a table command puts the cursor: the cell Cell of
// the row Row (Off bytes into its text, clamped to it). Row may be the row
// after the table: a new row is made there. A Cell of -1 keeps the column
// (on a rule).
type cellTarget struct {
	Row, Cell, Off int
}

// tableEdit aligns the table of row, asks target where the cursor goes in
// the aligned table (start and end are its rows), makes a new row when it
// goes after the table, and returns the Edit.
func tableEdit(rows [][]byte, row, col int, target func(work [][]byte, start, end int) cellTarget) (Edit, error) {
	start, end, ok := tableRange(rows, row)
	if !ok {
		return Edit{}, ErrNotTable
	}
	work := copyRows(rows, 0, len(rows))
	work = append(append(work[:start:start], alignTable(work, start, end)...), work[end:]...)

	t := target(work, start, end)
	if t.Row >= end {
		_, at := indentOf(work[start])
		newRow := append(append([]byte(nil), work[start][:at]...), '|')
		work = append(work[:end:end], append([][]byte{newRow}, work[end:]...)...)
		end++
		work = append(append(work[:start:start], alignTable(work, start, end)...), work[end:]...)
		t.Row = end - 1
	}

	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = t.Row, min(col, len(work[t.Row]))
	if t.Cell >= 0 {
		s, en := cellStart(work[t.Row], t.Cell)
		e.CursorCol = min(s+t.Off, max(en, s))
	}
	return e, nil
}

func ruleRow(work [][]byte, r int) bool { return isRule(bytes.TrimLeft(work[r], " \t")) }

// columns is the number of columns of the aligned table [start, end).
func columns(work [][]byte, start, end int) int {
	for r := start; r < end; r++ {
		if !ruleRow(work, r) {
			return len(cells(bytes.TrimLeft(work[r], " \t")))
		}
	}
	return 1
}

// AlignTable aligns the table the cursor is in (C-c C-c); the cursor stays
// in its cell.
func AlignTable(rows [][]byte, row, col int) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, ErrNotTable
	}
	n := max(cellOf(rows[row], col), 0)
	s, _ := cellStart(rows[row], n)
	off := max(col-s, 0)
	return tableEdit(rows, row, col, func(work [][]byte, start, end int) cellTarget {
		if ruleRow(work, row) {
			return cellTarget{Row: row, Cell: -1}
		}
		return cellTarget{Row: row, Cell: n, Off: off}
	})
}

// TableNextCell aligns the table and goes to the next cell (Tab): at the
// end of a row to the first cell of the next row that is not a rule; after
// the last cell of the table a new row is made. A rule written as "|-" is
// drawn across the table.
func TableNextCell(rows [][]byte, row, col int) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, ErrNotTable
	}
	n := cellOf(rows[row], col)
	return tableEdit(rows, row, col, func(work [][]byte, start, end int) cellTarget {
		ncols := columns(work, start, end)
		r, c := row, n+1
		if ruleRow(work, r) {
			r, c = r+1, 0
		}
		for ; r < end; r, c = r+1, 0 {
			if c < ncols && !ruleRow(work, r) {
				return cellTarget{Row: r, Cell: c}
			}
		}
		return cellTarget{Row: end, Cell: 0}
	})
}

// TablePrevCell aligns the table and goes to the cell before (S-Tab); in
// the first cell the cursor stays.
func TablePrevCell(rows [][]byte, row, col int) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, ErrNotTable
	}
	n := cellOf(rows[row], col)
	return tableEdit(rows, row, col, func(work [][]byte, start, end int) cellTarget {
		ncols := columns(work, start, end)
		r, c := row, n-1
		if ruleRow(work, r) {
			r, c = r-1, ncols-1
		}
		for ; r >= start; r, c = r-1, ncols-1 {
			if c >= 0 && !ruleRow(work, r) {
				return cellTarget{Row: r, Cell: c}
			}
		}
		return cellTarget{Row: row, Cell: max(n, 0)}
	})
}

// TableNextRow aligns the table and goes to the same cell of the next row
// that is not a rule (RET); after the last row a new row is made.
func TableNextRow(rows [][]byte, row, col int) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, ErrNotTable
	}
	n := max(cellOf(rows[row], col), 0)
	return tableEdit(rows, row, col, func(work [][]byte, start, end int) cellTarget {
		for r := row + 1; r < end; r++ {
			if !ruleRow(work, r) {
				return cellTarget{Row: r, Cell: n}
			}
		}
		return cellTarget{Row: end, Cell: n}
	})
}
