package org

import (
	"reflect"
	"strings"
	"testing"
)

// apply returns the text after e.
func apply(rows [][]byte, e Edit) string {
	var out [][]byte
	out = append(out, rows[:e.Start]...)
	out = append(out, e.Rows...)
	out = append(out, rows[e.End:]...)
	var s []string
	for _, r := range out {
		s = append(s, string(r))
	}
	return strings.Join(s, "\n")
}

const tree = `* A
a text
** A1
a1 text
** A2
*** A2x
* B
b text`

func TestLevels(t *testing.T) {
	rows := rowsOf(tree)
	for _, tc := range []struct {
		name string
		f    func([][]byte, int, int) (Edit, error)
		row  int
		want string
		err  error
	}{
		{"demote headline", DemoteHeadline, 2, strings.Replace(tree, "** A1", "*** A1", 1), nil},
		{"promote headline", PromoteHeadline, 4, strings.Replace(tree, "** A2", "* A2", 1), nil},
		{"promote top", PromoteHeadline, 0, "", ErrPromoteTop},
		{"not a headline", PromoteHeadline, 1, "", ErrNotHeadline},
		{"demote subtree", DemoteSubtree, 4, strings.Replace(strings.Replace(tree, "** A2", "*** A2", 1), "*** A2x", "**** A2x", 1), nil},
		{"promote subtree", PromoteSubtree, 4, strings.Replace(strings.Replace(tree, "** A2", "* A2", 1), "*** A2x", "** A2x", 1), nil},
		{"promote subtree with a top", PromoteSubtree, 0, "", ErrPromoteTop},
	} {
		e, err := tc.f(rows, tc.row, 3)
		if err != tc.err {
			t.Errorf("%s: err %v", tc.name, err)
			continue
		}
		if err == nil {
			if got := apply(rows, e); got != tc.want {
				t.Errorf("%s:\n%s", tc.name, got)
			}
		}
	}
	// The cursor follows the stars.
	e, _ := DemoteHeadline(rows, 2, 3)
	if e.CursorRow != 2 || e.CursorCol != 4 {
		t.Errorf("cursor %d,%d", e.CursorRow, e.CursorCol)
	}
}

func TestMoveSubtree(t *testing.T) {
	rows := rowsOf(tree)
	e, err := MoveSubtreeDown(rows, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "* B\nb text\n* A\na text\n** A1\na1 text\n** A2\n*** A2x"
	if got := apply(rows, e); got != want {
		t.Fatalf("down:\n%s", got)
	}
	if e.CursorRow != 2 || !reflect.DeepEqual(e.Moves, []Move{{From: 6, To: 0, Count: 2}, {From: 0, To: 2, Count: 6}}) {
		t.Fatalf("cursor %d moves %+v", e.CursorRow, e.Moves)
	}

	e, err = MoveSubtreeUp(rows, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	want = "* A\na text\n** A2\n*** A2x\n** A1\na1 text\n* B\nb text"
	if got := apply(rows, e); got != want || e.CursorRow != 2 {
		t.Fatalf("up (cursor %d):\n%s", e.CursorRow, got)
	}

	for _, row := range []int{2} { // A1 has no previous sibling
		if _, err := MoveSubtreeUp(rows, row, 0); err != ErrMoveLimit {
			t.Errorf("row %d: %v", row, err)
		}
	}
	if _, err := MoveSubtreeDown(rows, 4, 0); err != ErrMoveLimit { // A2: no next sibling under A
		t.Errorf("A2 down: %v", err)
	}
}

func TestInsertHeading(t *testing.T) {
	rows := rowsOf(tree)
	e := InsertHeading(rows, 3) // in A1's text
	if got := apply(rows, e); got != strings.Replace(tree, "a1 text\n", "a1 text\n** \n", 1) || e.CursorRow != 4 || e.CursorCol != 3 {
		t.Fatalf("(cursor %d,%d)\n%s", e.CursorRow, e.CursorCol, got)
	}
	rows = rowsOf("text\n* A")
	if got := apply(rows, InsertHeading(rows, 0)); got != "text\n* \n* A" {
		t.Fatalf("before the first:\n%s", got)
	}
}

func TestNavigation(t *testing.T) {
	rows := rowsOf(tree)
	all := func(int) bool { return true }
	check := func(name string, got int, err error, want int) {
		t.Helper()
		if err != nil || got != want {
			t.Errorf("%s: %d %v, want %d", name, got, err, want)
		}
	}
	r, err := NextHeading(rows, 1, all)
	check("next", r, err, 2)
	r, err = NextHeading(rows, 1, func(row int) bool { return row != 2 && row != 4 })
	check("next visible", r, err, 5)
	r, err = PrevHeading(rows, 3, all)
	check("prev", r, err, 2)
	r, err = ForwardSameLevel(rows, 1)
	check("forward", r, err, 6)
	r, err = BackwardSameLevel(rows, 4)
	check("backward", r, err, 2)
	r, err = BackwardSameLevel(rows, 3)
	check("backward from text", r, err, 2)
	r, err = UpHeading(rows, 5)
	check("up", r, err, 4)
	if _, err := UpHeading(rows, 0); err != ErrTopLevel {
		t.Errorf("up from top: %v", err)
	}
	if _, err := ForwardSameLevel(rows, 4); err != ErrNoNextSame {
		t.Errorf("forward from last: %v", err)
	}
}

func TestTodoPriorityTags(t *testing.T) {
	rows := rowsOf("#+TODO: TODO NEXT | DONE\n* Task :x:")
	var seen []string
	for i := 0; i < 4; i++ {
		e, err := CycleTodo(rows, 1, 2)
		if err != nil {
			t.Fatal(err)
		}
		rows[1] = e.Rows[0]
		seen = append(seen, strings.Fields(string(rows[1]))[1])
	}
	if !reflect.DeepEqual(seen, []string{"TODO", "NEXT", "DONE", "Task"}) {
		t.Fatalf("todo cycle: %v", seen)
	}
	// The tags are aligned to the column 77.
	if r := string(rows[1]); len(r) != TagsColumn || !strings.HasSuffix(r, " :x:") {
		t.Fatalf("aligned: %q (%d)", r, len(r))
	}

	var prios []string
	for i := 0; i < 3; i++ {
		e, _ := PriorityUp(rows, 1, 2)
		rows[1] = e.Rows[0]
		prios = append(prios, strings.Fields(string(rows[1]))[1])
	}
	if !reflect.DeepEqual(prios, []string{"[#B]", "[#A]", "Task"}) {
		t.Fatalf("priority up: %v", prios)
	}
	e, _ := PriorityDown(rows, 1, 2)
	e2, _ := PriorityDown([][]byte{nil, e.Rows[0]}, 1, 2)
	if f := strings.Fields(string(e2.Rows[0])); f[1] != "[#C]" {
		t.Fatalf("priority down: %v", f)
	}

	tags, err := ParseTags(" :a:b, c ")
	if err != nil || !reflect.DeepEqual(tags, []string{"a", "b", "c"}) {
		t.Fatalf("tags %v %v", tags, err)
	}
	if _, err := ParseTags("a-b"); err == nil {
		t.Fatal("a-b is no tag")
	}
	e, _ = SetTags(rows, 1, 4, nil)
	if string(e.Rows[0]) != "* Task" || e.CursorCol != 4 {
		t.Fatalf("no tags: %q %d", e.Rows[0], e.CursorCol)
	}
	// A long title with wide characters: one space before the tags.
	rows = rowsOf("* " + strings.Repeat("日本語", 13))
	e, _ = SetTags(rows, 0, 0, []string{"t"})
	if !strings.HasSuffix(string(e.Rows[0]), "語 :t:") {
		t.Fatalf("long: %q", e.Rows[0])
	}
	if got := AllTags(rowsOf("* a :x:y:\n* b :y:z:")); !reflect.DeepEqual(got, []string{"x", "y", "z"}) {
		t.Fatalf("all tags %v", got)
	}
}
