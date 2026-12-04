package org

import (
	"testing"
)

const list = `* Tasks [/] [%]
- [ ] one
- [ ] two [/]
  - [ ] two.a
  - [ ] two.b
- [X] three

1. first
2. second
   more text
5. third`

func TestItems(t *testing.T) {
	rows := rowsOf(list)
	items := Items(Parse(rows), rows)
	if len(items) != 8 {
		t.Fatalf("%d items: %+v", len(items), items)
	}
	two := items[1]
	if two.Row != 2 || two.End != 4 || two.Checkbox != ' ' || two.Parent != -1 {
		t.Errorf("two: %+v", two)
	}
	if items[2].Parent != 1 || items[3].Parent != 1 {
		t.Errorf("children: %+v %+v", items[2], items[3])
	}
	if it := items[6]; it.Bullet != "2." || it.End != 9 || it.TextCol != 3 {
		t.Errorf("second: %+v", it)
	}
	if got := len(siblings(items, rows, 0)); got != 3 {
		t.Errorf("siblings of one: %d", got)
	}
	if got := len(siblings(items, rows, 5)); got != 3 { // first, second, third
		t.Errorf("siblings of first: %d", got)
	}
	if !InList(rows, 3) || !InList(rows, 9) || InList(rows, 0) || InList(rows, 6) {
		t.Error("InList")
	}
}

func TestToggleCheckbox(t *testing.T) {
	rows := rowsOf(list)
	e, err := ToggleCheckbox(rows, 3, 0) // two.a
	if err != nil {
		t.Fatal(err)
	}
	rows = rowsOf(apply(rows, e))
	for row, want := range map[int]string{
		0: "* Tasks [1/3] [33%]",
		2: "- [-] two [1/2]",
		3: "  - [X] two.a",
	} {
		if string(rows[row]) != want {
			t.Errorf("row %d: %q", row, rows[row])
		}
	}
	e, _ = ToggleCheckbox(rows, 4, 0) // two.b: two is done
	rows = rowsOf(apply(rows, e))
	if string(rows[2]) != "- [X] two [2/2]" || string(rows[0]) != "* Tasks [2/3] [66%]" {
		t.Errorf("all children: %q %q", rows[2], rows[0])
	}
	if _, err := ToggleCheckbox(rows, 8, 0); err != ErrNoCheckbox {
		t.Errorf("no checkbox: %v", err)
	}
}

func TestInsertItem(t *testing.T) {
	rows := rowsOf(list)
	e, err := InsertItem(rows, 8, false) // in "2. second"'s more text
	if err != nil {
		t.Fatal(err)
	}
	got := rowsOf(apply(rows, e))
	if string(got[10]) != "3. " || string(got[11]) != "4. third" || e.CursorRow != 10 || e.CursorCol != 3 {
		t.Fatalf("ordered (cursor %d,%d): %q %q", e.CursorRow, e.CursorCol, got[10], got[11])
	}
	e, _ = InsertItem(rows, 3, false) // two.a: a checkbox like it
	got = rowsOf(apply(rows, e))
	if string(got[4]) != "  - [ ] " {
		t.Fatalf("checkbox: %q", got[4])
	}
	if _, err := InsertItem(rows, 0, false); err != ErrNotItem {
		t.Fatalf("headline: %v", err)
	}
}

func TestShiftAndMoveItem(t *testing.T) {
	rows := rowsOf("- a\n- b\n  - c\n- d")
	e, err := ShiftItem(rows, 1, 2, +1, true) // b under a, with c
	if err != nil {
		t.Fatal(err)
	}
	if got := apply(rows, e); got != "- a\n  - b\n    - c\n- d" || e.CursorCol != 4 {
		t.Fatalf("indent with children (col %d):\n%s", e.CursorCol, got)
	}
	e, _ = ShiftItem(rows, 1, 2, +1, false) // b only
	if got := apply(rows, e); got != "- a\n  - b\n  - c\n- d" {
		t.Fatalf("indent item only:\n%s", got)
	}
	e, _ = ShiftItem(rows, 2, 4, -1, true) // c out
	if got := apply(rows, e); got != "- a\n- b\n- c\n- d" {
		t.Fatalf("outdent:\n%s", got)
	}
	if _, err := ShiftItem(rows, 0, 0, +1, true); err == nil {
		t.Fatal("the first item cannot be indented")
	}
	if _, err := ShiftItem(rows, 0, 0, -1, true); err == nil {
		t.Fatal("a top item cannot be outdented")
	}

	e, err = MoveItem(rows, 1, 0, +1) // b (with c) after d
	if err != nil {
		t.Fatal(err)
	}
	if got := apply(rows, e); got != "- a\n- d\n- b\n  - c" || e.CursorRow != 2 {
		t.Fatalf("move down (cursor %d):\n%s", e.CursorRow, got)
	}
	e, _ = MoveItem(rows, 3, 0, -1) // d before b
	if got := apply(rows, e); got != "- a\n- d\n- b\n  - c" || e.CursorRow != 1 {
		t.Fatalf("move up (cursor %d):\n%s", e.CursorRow, got)
	}
	if _, err := MoveItem(rows, 0, 0, -1); err == nil {
		t.Fatal("the first item cannot move up")
	}

	rows = rowsOf("1. a\n2. b\n3. c")
	e, _ = MoveItem(rows, 2, 0, -1)
	if got := apply(rows, e); got != "1. a\n2. c\n3. b" {
		t.Fatalf("renumbered:\n%s", got)
	}
}

func TestTodoStatistics(t *testing.T) {
	rows := rowsOf("* Project [0/2]\n** TODO a\n** TODO b\n** c")
	e, err := CycleTodo(rows, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := rowsOf(apply(rows, e))
	if string(got[0]) != "* Project [1/2]" || string(got[1]) != "** DONE a" {
		t.Fatalf("todo: %q %q", got[0], got[1])
	}
	rows = got
	e, _ = CycleTodo(rows, 2, 0)
	got = rowsOf(apply(rows, e))
	if string(got[0]) != "* Project [2/2]" {
		t.Fatalf("cookie: %q", got[0])
	}
}
