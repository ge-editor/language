package org

import (
	"strings"
	"testing"
)

func toggleRows(s string) [][]byte {
	var rows [][]byte
	for _, l := range strings.Split(s, "\n") {
		rows = append(rows, []byte(l))
	}
	return rows
}

// applyToggle returns rows with e made.
func applyToggle(rows [][]byte, e Edit) [][]byte {
	out := copyRows(rows, 0, e.Start)
	out = append(out, e.Rows...)
	return append(out, copyRows(rows, e.End, len(rows))...)
}

func TestToggleAt(t *testing.T) {
	rows := toggleRows("** TODO [#A] Title\n* Plain\n- [ ] item\n- no box")
	cases := []struct {
		row, col int
		want     PartKind
		ok       bool
	}{
		{0, 0, PartTodo, true},     // the stars
		{0, 2, PartTodo, true},     // the blank after them
		{0, 3, PartTodo, true},     // the keyword
		{0, 7, PartTodo, true},     // right after the keyword
		{0, 8, PartPriority, true}, // [#A]
		{0, 11, PartPriority, true},
		{0, 13, PartNone, false}, // the title: case conversion
		{1, 0, PartTodo, true},
		{1, 3, PartNone, false},
		{2, 2, PartCheckbox, true},
		{2, 6, PartNone, false},
		{3, 0, PartNone, false},
	}
	for _, c := range cases {
		got, ok := ToggleAt(rows, c.row, c.col)
		if got != c.want || ok != c.ok {
			t.Errorf("ToggleAt(%d, %d) = %v, %v; want %v, %v", c.row, c.col, got, ok, c.want, c.ok)
		}
	}
}

func TestStepToggleTodo(t *testing.T) {
	rows := toggleRows("#+TODO: TODO NEXT | DONE\n* Task")
	var seen []string
	for i := 0; i < 4; i++ {
		e, err := StepToggle(rows, 1, PartTodo, +1)
		if err != nil {
			t.Fatal(err)
		}
		rows = applyToggle(rows, e)
		seen = append(seen, string(rows[1]))
	}
	want := []string{"* TODO Task", "* NEXT Task", "* DONE Task", "* Task"}
	if strings.Join(seen, "|") != strings.Join(want, "|") {
		t.Errorf("forward = %q, want %q", seen, want)
	}

	e, err := StepToggle(rows, 1, PartTodo, -1)
	if err != nil {
		t.Fatal(err)
	}
	rows = applyToggle(rows, e)
	if got := string(rows[1]); got != "* DONE Task" {
		t.Errorf("backward from none = %q", got)
	}
	if e.CursorCol != 2 {
		t.Errorf("cursor = %d, want 2 (the keyword)", e.CursorCol)
	}
	if s, en, _ := ToggleRange(rows, 1, PartTodo); s != 2 || en != 6 {
		t.Errorf("range = %d..%d", s, en)
	}
	if l := ToggleLabel(rows, 1, PartTodo); l != "DONE" {
		t.Errorf("label = %q", l)
	}
}

func TestStepToggleTodoNoneShowsStars(t *testing.T) {
	rows := toggleRows("*** Task")
	if s, e, ok := ToggleRange(rows, 0, PartTodo); !ok || s != 0 || e != 3 {
		t.Errorf("range = %d..%d %v, want the stars", s, e, ok)
	}
	if l := ToggleLabel(rows, 0, PartTodo); l != "(none)" {
		t.Errorf("label = %q", l)
	}
}

func TestStepToggleTodoStatistics(t *testing.T) {
	rows := toggleRows("* Parent [0/1]\n** TODO Child")
	e, err := StepToggle(rows, 1, PartTodo, +1)
	if err != nil {
		t.Fatal(err)
	}
	rows = applyToggle(rows, e)
	if got := string(rows[0]); got != "* Parent [1/1]" {
		t.Errorf("parent = %q", got)
	}
}

func TestStepTogglePriority(t *testing.T) {
	rows := toggleRows("* TODO [#C] Task")
	e, _ := StepToggle(rows, 0, PartPriority, +1)
	rows = applyToggle(rows, e)
	if got := string(rows[0]); got != "* TODO [#A] Task" {
		t.Errorf("C+1 = %q", got)
	}
	e, _ = StepToggle(rows, 0, PartPriority, -1)
	rows = applyToggle(rows, e)
	if got := string(rows[0]); got != "* TODO [#C] Task" {
		t.Errorf("A-1 = %q", got)
	}
	e, _ = DeleteToggle(rows, 0, PartPriority)
	rows = applyToggle(rows, e)
	if got := string(rows[0]); got != "* TODO Task" {
		t.Errorf("delete = %q", got)
	}
}

func TestStepToggleCheckbox(t *testing.T) {
	rows := toggleRows("- parent [0/1]\n  - [ ] child")
	e, err := StepToggle(rows, 1, PartCheckbox, +1)
	if err != nil {
		t.Fatal(err)
	}
	rows = applyToggle(rows, e)
	if got := string(rows[1]); got != "  - [X] child" {
		t.Errorf("child = %q", got)
	}
	if got := string(rows[0]); got != "- parent [1/1]" {
		t.Errorf("parent = %q", got)
	}
	e, _ = DeleteToggle(rows, 1, PartCheckbox)
	rows = applyToggle(rows, e)
	if got := string(rows[1]); got != "  - child" {
		t.Errorf("delete = %q", got)
	}
}

func TestStepToggleCheckboxComputed(t *testing.T) {
	rows := toggleRows("- [-] parent\n  - [X] a\n  - [ ] b")
	if _, err := StepToggle(rows, 0, PartCheckbox, +1); err != ErrToggleComputed {
		t.Errorf("err = %v, want ErrToggleComputed", err)
	}
}
