package org

import "testing"

const table = `text
| Name | Qty|
|-
|apple|3|
| 日本語 | 12 |
end`

func TestAlignTable(t *testing.T) {
	rows := rowsOf(table)
	e, err := AlignTable(rows, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := `text
| Name   | Qty |
|--------+-----|
| apple  |   3 |
| 日本語 |  12 |
end`
	if got := apply(rows, e); got != want {
		t.Fatalf("aligned:\n%s", got)
	}
	if e.CursorRow != 3 || e.CursorCol != 3 { // in "apple", one byte in
		t.Fatalf("cursor %d,%d", e.CursorRow, e.CursorCol)
	}
	if _, err := AlignTable(rows, 0, 0); err != ErrNotTable {
		t.Fatalf("off a table: %v", err)
	}
}

func TestTableMoves(t *testing.T) {
	rows := rowsOf(table)
	e, _ := TableNextCell(rows, 1, 3) // Name -> Qty
	if e.CursorRow != 1 || e.CursorCol != 11 {
		t.Fatalf("next cell: %d,%d", e.CursorRow, e.CursorCol)
	}
	rows = rowsOf(apply(rows, e))
	e, _ = TableNextCell(rows, 1, 11) // Qty -> next row, over the rule
	if e.CursorRow != 3 || e.CursorCol != 2 {
		t.Fatalf("next row: %d,%d", e.CursorRow, e.CursorCol)
	}
	e, _ = TablePrevCell(rows, 3, 2) // back over the rule
	if e.CursorRow != 1 || e.CursorCol != 11 {
		t.Fatalf("prev cell: %d,%d", e.CursorRow, e.CursorCol)
	}
	e, _ = TableNextCell(rows, 4, 16) // after the last cell: a new row
	got := rowsOf(apply(rows, e))
	if string(got[5]) != "|        |     |" || e.CursorRow != 5 || e.CursorCol != 2 || string(got[6]) != "end" {
		t.Fatalf("new row (cursor %d,%d): %q", e.CursorRow, e.CursorCol, got[5])
	}
	e, _ = TableNextRow(rows, 3, 13) // Qty of apple -> Qty of 日本語
	if e.CursorRow != 4 || e.CursorCol != 15 {
		t.Fatalf("next row same cell: %d,%d", e.CursorRow, e.CursorCol)
	}
	e, _ = TableNextRow(rows, 4, 2)
	got = rowsOf(apply(rows, e))
	if e.CursorRow != 5 || string(got[5]) != "|        |     |" {
		t.Fatalf("RET at the end (cursor %d): %q", e.CursorRow, got[5])
	}
}
