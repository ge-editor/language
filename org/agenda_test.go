package org

import (
	"testing"
	"time"
)

func TestAgenda(t *testing.T) {
	src := `#+TODO: TODO NEXT | DONE
* TODO Weekly meeting
SCHEDULED: <2026-12-01 Tue 10:00 +1w>
* TODO Report
DEADLINE: <2026-12-10 Thu>
* TODO Late report
DEADLINE: <2026-12-02 Wed>
* TODO Old task
SCHEDULED: <2026-12-01 Tue>
* DONE Finished
SCHEDULED: <2026-12-01 Tue>
* Party <2026-12-05 Sat 18:00>
* Far deadline
DEADLINE: <2027-01-30 Sat -60d>
* NEXT Not dated`
	entries := Entries("a.org", rowsOf(src))
	today := time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local) // Friday
	items := Agenda(entries, today, 7, today)
	var got []string
	for _, it := range items {
		got = append(got, it.Day.Format("01-02")+" "+it.Time+" "+it.Kind+" "+it.Entry.Title)
	}
	want := []string{
		// A repeated entry that is not done is late from its first day.
		"12-04 10:00 Sched. 3x: Weekly meeting",
		"12-04  In  6 d.: Report",
		"12-04   2 d. ago: Late report",
		"12-04  In 57 d.: Far deadline",
		"12-04  Sched. 3x: Old task",
		"12-05 18:00  Party",
		"12-08 10:00 Scheduled: Weekly meeting",
		"12-10  Deadline: Report",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d items:\n%q", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d: %q, want %q", i, got[i], want[i])
		}
	}

	todo := TodoList(entries)
	if len(todo) != 5 || todo[4].Title != "Not dated" {
		t.Fatalf("todo list: %d", len(todo))
	}
	if l := todo[0].Line(); l != "TODO Weekly meeting" {
		t.Fatalf("line %q", l)
	}
}
