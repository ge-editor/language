package org

import (
	"strings"
	"testing"
	"time"
)

func TestTimestampRoundTrip(t *testing.T) {
	for _, s := range []string{
		"<2026-12-03 Thu>",
		"[2026-12-03 Thu 09:05]",
		"<2026-12-03 Thu 10:00-11:30 +1w -2d>",
		"<2026-12-03 木>",
	} {
		ts, err := ParseTimestamp(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if got := ts.String(); got != s {
			t.Errorf("%s -> %s", s, got)
		}
	}
	for _, s := range []string{"<2026-02-30 Mon>", "<2026-12-03 Thu]", "2026-12-03"} {
		if _, err := ParseTimestamp(s); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
}

func TestParseDateInput(t *testing.T) {
	now := time.Date(2026, 12, 3, 15, 4, 0, 0, time.Local) // a Thursday
	for in, want := range map[string]string{
		"":                "<2026-12-03 Thu>",
		"today":           "<2026-12-03 Thu>",
		"tomorrow":        "<2026-12-04 Fri>",
		"+3":              "<2026-12-06 Sun>",
		"+2w":             "<2026-12-17 Thu>",
		"+1m":             "<2027-01-03 Sun>",
		"-1d":             "<2026-12-02 Wed>",
		"fri":             "<2026-12-04 Fri>",
		"thursday":        "<2026-12-03 Thu>",
		"mon 9:30":        "<2026-12-07 Mon 09:30>",
		"2027-01-15":      "<2027-01-15 Fri>",
		"2027/1/15 14:00": "<2027-01-15 Fri 14:00>",
		"12-25":           "<2026-12-25 Fri>",
		"1-10":            "<2027-01-10 Sun>", // the next one
		"10:00":           "<2026-12-03 Thu 10:00>",
	} {
		ts, err := ParseDateInput(in, now)
		if err != nil || ts.String() != want {
			t.Errorf("%q: %s %v, want %s", in, ts.String(), err, want)
		}
	}
	for _, in := range []string{"2026-13-01", "+3x", "fri sat", "abc"} {
		if _, err := ParseDateInput(in, now); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestShiftTimestamp(t *testing.T) {
	line := "SCHEDULED: <2026-12-31 Thu 23:55>"
	rows := rowsOf(line)
	at := func(part string) int { return strings.Index(line, part) }
	for _, tc := range []struct {
		col, delta int
		want       string
	}{
		{at("2026"), 1, "<2027-12-31 Fri 23:55>"},
		{at("-12-") + 1, 1, "<2027-01-31 Sun 23:55>"},
		{at("31"), 1, "<2027-01-01 Fri 23:55>"},
		{at("Thu"), -1, "<2026-12-30 Wed 23:55>"},
		{at("23:"), 1, "<2027-01-01 Fri 00:55>"},
		{at(":55") + 1, 1, "<2027-01-01 Fri 00:00>"},
	} {
		e, err := ShiftTimestamp(rows, 0, tc.col, tc.delta)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(e.Rows[0]); got != "SCHEDULED: "+tc.want {
			t.Errorf("col %d: %s", tc.col, got)
		}
	}
	if _, err := ShiftTimestamp(rows, 0, 2, 1); err != ErrNoTimestamp {
		t.Errorf("off a timestamp: %v", err)
	}
}

func TestSetPlanning(t *testing.T) {
	rows := rowsOf("* A\ntext\n* B")
	e, err := SetPlanning(rows, 1, 2, "SCHEDULED", "<2026-12-03 Thu>")
	if err != nil {
		t.Fatal(err)
	}
	got := apply(rows, e)
	if got != "* A\nSCHEDULED: <2026-12-03 Thu>\ntext\n* B" || e.CursorRow != 2 {
		t.Fatalf("add (cursor %d):\n%s", e.CursorRow, got)
	}
	rows = rowsOf(got)
	e, _ = SetPlanning(rows, 0, 0, "DEADLINE", "<2026-12-10 Thu>")
	got = apply(rows, e)
	if got != "* A\nSCHEDULED: <2026-12-03 Thu> DEADLINE: <2026-12-10 Thu>\ntext\n* B" {
		t.Fatalf("second:\n%s", got)
	}
	if s, _ := PlanningStamp(rowsOf(got), 2, "DEADLINE"); s != "<2026-12-10 Thu>" {
		t.Fatalf("stamp %q", s)
	}
	rows = rowsOf(got)
	e, _ = SetPlanning(rows, 0, 0, "SCHEDULED", "")
	rows = rowsOf(apply(rows, e))
	e, _ = SetPlanning(rows, 2, 0, "DEADLINE", "") // on "text"
	if got := apply(rows, e); got != "* A\ntext\n* B" || e.CursorRow != 1 {
		t.Fatalf("removed (cursor %d):\n%s", e.CursorRow, got)
	}
	if _, err := SetPlanning(rowsOf("text"), 0, 0, "DEADLINE", "<2026-12-10 Thu>"); err != ErrNoHeadline {
		t.Fatalf("before a headline: %v", err)
	}
}

func TestSetProperty(t *testing.T) {
	rows := rowsOf("* A\nSCHEDULED: <2026-12-03 Thu>\ntext")
	e, err := SetProperty(rows, 2, 0, "ID", "abc")
	if err != nil {
		t.Fatal(err)
	}
	got := apply(rows, e)
	want := "* A\nSCHEDULED: <2026-12-03 Thu>\n:PROPERTIES:\n:ID:       abc\n:END:\ntext"
	if got != want || e.CursorRow != 5 {
		t.Fatalf("new drawer (cursor %d):\n%s", e.CursorRow, got)
	}
	rows = rowsOf(got)
	e, _ = SetProperty(rows, 0, 0, "Effort", "1:00")
	rows = rowsOf(apply(rows, e))
	e, _ = SetProperty(rows, 0, 0, "id", "xyz")
	got = apply(rows, e)
	if !strings.Contains(got, ":ID:       xyz\n:Effort:   1:00\n") {
		t.Fatalf("update:\n%s", got)
	}
	props, _ := Properties(rowsOf(got), 0)
	if len(props) != 2 || props[0] != [2]string{"ID", "xyz"} {
		t.Fatalf("props %v", props)
	}
	if keys := AllPropertyKeys(rowsOf(got)); len(keys) != 2 {
		t.Fatalf("keys %v", keys)
	}
	rows = rowsOf(got)
	e, _ = SetProperty(rows, 0, 0, "ID", "")
	rows = rowsOf(apply(rows, e))
	e, _ = SetProperty(rows, 0, 0, "EFFORT", "")
	if got := apply(rows, e); got != "* A\nSCHEDULED: <2026-12-03 Thu>\ntext" {
		t.Fatalf("drawer removed:\n%s", got)
	}
	if _, err := SetProperty(rows, 0, 0, "a b", "x"); err == nil {
		t.Fatal("bad key")
	}
}
