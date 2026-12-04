package org

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Timestamps: "<2026-12-03 Thu>", "<2026-12-03 Thu 10:00>",
// "<2026-12-03 Thu 10:00-11:30 +1w>", and inactive ones in [ ].

// Timestamp is a parsed timestamp.
type Timestamp struct {
	Active  bool // < > (an inactive one is in [ ])
	Date    time.Time
	HasTime bool
	EndTime string // "11:30" of "10:00-11:30", "" if none
	Rest    string // what follows: a repeater, a warning delay ("+1w -3d")

	weekdayJa bool // the day of the week was written in Japanese
}

var timestampRe = regexp.MustCompile(`^([<\[])(\d{4})-(\d{2})-(\d{2})(?: +([^ \d>\]][^ >\]]*))?(?: +(\d{1,2}):(\d{2})(?:-(\d{1,2}:\d{2}))?)?((?: +[^>\]]*)?)([>\]])$`)

// ParseTimestamp parses a timestamp, with its brackets.
func ParseTimestamp(s string) (Timestamp, error) {
	m := timestampRe.FindStringSubmatch(s)
	if m == nil || (m[1] == "<") != (m[10] == ">") {
		return Timestamp{}, fmt.Errorf("not a timestamp: %s", s)
	}
	y, _ := strconv.Atoi(m[2])
	mo, _ := strconv.Atoi(m[3])
	d, _ := strconv.Atoi(m[4])
	ts := Timestamp{Active: m[1] == "<", EndTime: m[8], Rest: strings.TrimSpace(m[9])}
	h, mi := 0, 0
	if m[6] != "" {
		ts.HasTime = true
		h, _ = strconv.Atoi(m[6])
		mi, _ = strconv.Atoi(m[7])
	}
	ts.Date = time.Date(y, time.Month(mo), d, h, mi, 0, 0, time.Local)
	if ts.Date.Month() != time.Month(mo) || ts.Date.Day() != d {
		return Timestamp{}, fmt.Errorf("no such date: %s", s)
	}
	ts.weekdayJa = strings.ContainsAny(m[5], "日月火水木金土")
	return ts, nil
}

var weekdaysJa = []string{"日", "月", "火", "水", "木", "金", "土"}

// String writes the timestamp, the day of the week in English (or in
// Japanese, as it was read).
func (t Timestamp) String() string {
	open, closeCh := "[", "]"
	if t.Active {
		open, closeCh = "<", ">"
	}
	wd := t.Date.Format("Mon")
	if t.weekdayJa {
		wd = weekdaysJa[t.Date.Weekday()]
	}
	s := open + t.Date.Format("2006-01-02") + " " + wd
	if t.HasTime {
		s += " " + t.Date.Format("15:04")
		if t.EndTime != "" {
			s += "-" + t.EndTime
		}
	}
	if t.Rest != "" {
		s += " " + t.Rest
	}
	return s + closeCh
}

// ParseDateInput reads a date as a user types it, relative to now:
//
//	2026-12-10  2026/12/10  12-10  12/10   a date (without the year: the next one)
//	today  .  tomorrow  yesterday
//	+3  +3d  +2w  +1m  +1y  -1d         from today
//	mon ... sun, monday ... sunday      the next one (today if it is that day)
//
// with an optional time anywhere: "fri 10:00", "+1d 9:30".
func ParseDateInput(s string, now time.Time) (Timestamp, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	ts := Timestamp{Active: true, Date: today}
	hour, minute := -1, 0
	var dateSet bool
	for _, w := range strings.Fields(strings.ToLower(s)) {
		if h, m, ok := parseClock(w); ok {
			hour, minute = h, m
			continue
		}
		if dateSet {
			return Timestamp{}, fmt.Errorf("cannot read %q", s)
		}
		d, err := parseDateWord(w, today)
		if err != nil {
			return Timestamp{}, err
		}
		ts.Date, dateSet = d, true
	}
	if hour >= 0 {
		ts.HasTime = true
		ts.Date = time.Date(ts.Date.Year(), ts.Date.Month(), ts.Date.Day(), hour, minute, 0, 0, ts.Date.Location())
	}
	return ts, nil
}

func parseClock(w string) (int, int, bool) {
	hs, ms, ok := strings.Cut(w, ":")
	if !ok {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(hs)
	m, err2 := strconv.Atoi(ms)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(ms) != 2 {
		return 0, 0, false
	}
	return h, m, true
}

var weekdayNames = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday,
	"thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday,
}

func parseDateWord(w string, today time.Time) (time.Time, error) {
	switch w {
	case "today", ".":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	if wd, ok := weekdayNames[w]; ok {
		return today.AddDate(0, 0, (int(wd)-int(today.Weekday())+7)%7), nil
	}
	if w[0] == '+' || w[0] == '-' {
		unit := w[len(w)-1]
		num := w[1:]
		if unit >= 'a' && unit <= 'z' {
			num = w[1 : len(w)-1]
		} else {
			unit = 'd'
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			return time.Time{}, fmt.Errorf("cannot read %q", w)
		}
		if w[0] == '-' {
			n = -n
		}
		switch unit {
		case 'd':
			return today.AddDate(0, 0, n), nil
		case 'w':
			return today.AddDate(0, 0, 7*n), nil
		case 'm':
			return today.AddDate(0, n, 0), nil
		case 'y':
			return today.AddDate(n, 0, 0), nil
		}
		return time.Time{}, fmt.Errorf("unknown unit in %q (d, w, m, y)", w)
	}

	parts := strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '/' })
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return time.Time{}, fmt.Errorf("cannot read %q", w)
		}
		nums[i] = n
	}
	var y, m, d int
	switch len(nums) {
	case 3:
		y, m, d = nums[0], nums[1], nums[2]
	case 2:
		y, m, d = today.Year(), nums[0], nums[1]
	default:
		return time.Time{}, fmt.Errorf("cannot read %q", w)
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, today.Location())
	if t.Month() != time.Month(m) || t.Day() != d {
		return time.Time{}, fmt.Errorf("no such date: %s", w)
	}
	if len(nums) == 2 && t.Before(today) {
		t = t.AddDate(1, 0, 0) // the next one
	}
	return t, nil
}

// ---- The timestamp at the cursor ----

// TimestampAt returns the columns [start, end) of the timestamp of row
// that col is in.
func TimestampAt(row []byte, col int) (start, end int, ok bool) {
	for i := 0; i < len(row); i++ {
		if row[i] != '<' && row[i] != '[' {
			continue
		}
		if e := timestampEnd(row, i); e > 0 {
			if i <= col && col < e {
				return i, e, true
			}
			i = e - 1
		}
	}
	return 0, 0, false
}

// ErrNoTimestamp: S-Up / S-Down off a timestamp and off a headline.
var ErrNoTimestamp = errors.New("Not on a timestamp or a headline")

// ShiftTimestamp changes the part of the timestamp at the cursor by delta:
// the year, the month, the day (also on the day of the week), the hour or
// the minutes (by 5) (S-Up, S-Down).
func ShiftTimestamp(rows [][]byte, row, col, delta int) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, ErrNoTimestamp
	}
	line := rows[row]
	start, end, ok := TimestampAt(line, col)
	if !ok {
		return Edit{}, ErrNoTimestamp
	}
	ts, err := ParseTimestamp(string(line[start:end]))
	if err != nil {
		return Edit{}, err
	}

	// The part under the cursor, by its column in "<2026-12-03 Thu 10:00".
	off := col - start
	timeCol := bytes.IndexByte(line[start:end], ':') - 2 // where "HH" begins
	switch {
	case off >= 1 && off <= 4:
		ts.Date = ts.Date.AddDate(delta, 0, 0)
	case off >= 6 && off <= 7:
		ts.Date = ts.Date.AddDate(0, delta, 0)
	case ts.HasTime && timeCol > 0 && off >= timeCol && off < timeCol+2:
		ts.Date = ts.Date.Add(time.Duration(delta) * time.Hour)
	case ts.HasTime && timeCol > 0 && off >= timeCol+3 && off < timeCol+5:
		ts.Date = ts.Date.Add(time.Duration(5*delta) * time.Minute)
	default:
		ts.Date = ts.Date.AddDate(0, 0, delta)
	}

	stamp := []byte(ts.String())
	out := append(append(append([]byte(nil), line[:start]...), stamp...), line[end:]...)
	return Edit{
		Start: row, End: row + 1, Rows: [][]byte{out},
		CursorRow: row, CursorCol: min(col, start+len(stamp)-1),
		Moves: []Move{{From: row, To: row, Count: 1}},
	}, nil
}

// ---- SCHEDULED, DEADLINE ----

// planningRe finds "KEYWORD: <timestamp>" in a planning line.
var planningRe = regexp.MustCompile(`(SCHEDULED|DEADLINE|CLOSED):\s*([<\[][^>\]]*[>\]])`)

type planningItem struct{ keyword, stamp string }

func parsePlanning(line []byte) []planningItem {
	var out []planningItem
	for _, m := range planningRe.FindAllSubmatch(line, -1) {
		out = append(out, planningItem{string(m[1]), string(m[2])})
	}
	return out
}

// PlanningStamp returns the timestamp of keyword ("SCHEDULED", "DEADLINE")
// of the entry row is in, "" if it has none.
func PlanningStamp(rows [][]byte, row int, keyword string) (string, error) {
	d := Parse(rows)
	h, _, ok := headlineOf(d, row)
	if !ok {
		return "", ErrNoHeadline
	}
	if p := h.Row + 1; p < len(rows) && d.Lines[p].Kind == LinePlanning {
		for _, it := range parsePlanning(rows[p]) {
			if it.keyword == keyword {
				return it.stamp, nil
			}
		}
	}
	return "", nil
}

// SetPlanning sets the timestamp of keyword ("SCHEDULED", "DEADLINE") of
// the entry the cursor (row, col) is in; an empty stamp removes it. The
// planning line is the row under the headline; it is made when needed and
// removed when it has nothing left.
func SetPlanning(rows [][]byte, row, col int, keyword, stamp string) (Edit, error) {
	d := Parse(rows)
	h, _, ok := headlineOf(d, row)
	if !ok {
		return Edit{}, ErrNoHeadline
	}
	at := h.Row + 1
	var items []planningItem
	end := at
	if at < len(rows) && d.Lines[at].Kind == LinePlanning {
		items = parsePlanning(rows[at])
		end = at + 1
	}

	found := false
	kept := items[:0]
	for _, it := range items {
		if it.keyword == keyword {
			found = true
			if stamp == "" {
				continue
			}
			it.stamp = stamp
		}
		kept = append(kept, it)
	}
	if !found && stamp != "" {
		kept = append(kept, planningItem{keyword, stamp})
	}

	var out [][]byte
	if len(kept) > 0 {
		var parts []string
		for _, it := range kept {
			parts = append(parts, it.keyword+": "+it.stamp)
		}
		out = [][]byte{[]byte(strings.Join(parts, " "))}
	}

	e := Edit{Start: at, End: end, Rows: out, CursorRow: row, CursorCol: col}
	shift := len(out) - (end - at)
	switch {
	case row >= end:
		e.CursorRow += shift
	case row >= at: // on the planning line
		if len(out) == 0 {
			e.CursorRow, e.CursorCol = h.Row, 0
		} else {
			e.CursorCol = min(col, len(out[0]))
		}
	}
	return e, nil
}

// ---- Properties ----

// PropertyColumn is the width the key ":KEY:" of a property line is padded
// to (Org's org-property-format "%-10s %s").
const PropertyColumn = 10

// propertyDrawer returns the rows of the property drawer of the headline
// h: the :PROPERTIES: row and the :END: row; ok false if it has none. It is
// right under the headline, or under its planning line.
func propertyDrawer(d *Doc, h Headline) (begin, end int, ok bool) {
	at := h.Row + 1
	if at < len(d.Lines) && d.Lines[at].Kind == LinePlanning {
		at++
	}
	if at >= len(d.Lines) || d.Lines[at].Kind != LineDrawerBegin {
		return at, at, false
	}
	for i := at + 1; i < len(d.Lines); i++ {
		if d.Lines[i].Kind == LineDrawerEnd {
			return at, i, true
		}
	}
	return at, at, false
}

// isPropertiesRow reports whether row is ":PROPERTIES:".
func isPropertiesRow(row []byte) bool {
	return strings.EqualFold(string(bytes.TrimSpace(row)), ":PROPERTIES:")
}

// propertyOf splits a property line into its key and value.
func propertyOf(row []byte) (key, value string, ok bool) {
	e := PropertyKeyEnd(row)
	if e < 0 {
		return "", "", false
	}
	t := bytes.TrimLeft(row, " \t")
	key = string(t[1 : bytes.IndexByte(t[1:], ':')+1])
	return key, strings.TrimSpace(string(row[e:])), true
}

// Properties returns the properties of the entry row is in, in order.
func Properties(rows [][]byte, row int) ([][2]string, error) {
	d := Parse(rows)
	h, _, ok := headlineOf(d, row)
	if !ok {
		return nil, ErrNoHeadline
	}
	begin, end, ok := propertyDrawer(d, h)
	if !ok || !isPropertiesRow(rows[begin]) {
		return nil, nil
	}
	var out [][2]string
	for i := begin + 1; i < end; i++ {
		if k, v, ok := propertyOf(rows[i]); ok {
			out = append(out, [2]string{k, v})
		}
	}
	return out, nil
}

// AllPropertyKeys returns the keys of the properties of the document, each
// once, in the order they first appear.
func AllPropertyKeys(rows [][]byte) []string {
	d := Parse(rows)
	var out []string
	seen := map[string]bool{}
	for i, l := range d.Lines {
		if l.Kind != LineProperty {
			continue
		}
		if k, _, ok := propertyOf(rows[i]); ok && !seen[strings.ToUpper(k)] {
			seen[strings.ToUpper(k)] = true
			out = append(out, k)
		}
	}
	return out
}

// ValidPropertyKey reports whether key can be the key of a property: no
// blank and no ':'.
func ValidPropertyKey(key string) bool {
	return key != "" && !strings.ContainsAny(key, " \t:")
}

func propertyLine(key, value string) []byte {
	k := ":" + key + ":"
	if value == "" {
		return []byte(k)
	}
	return []byte(fmt.Sprintf("%-*s %s", PropertyColumn, k, value))
}

// SetProperty sets the property key of the entry the cursor (row, col) is
// in to value (C-c C-x p); an empty value removes it, and the drawer when
// it is left empty. The drawer is made under the headline (and its
// planning line) when there is none. Keys are matched without case.
func SetProperty(rows [][]byte, row, col int, key, value string) (Edit, error) {
	if !ValidPropertyKey(key) {
		return Edit{}, fmt.Errorf("Not a property name: %q", key)
	}
	d := Parse(rows)
	h, _, ok := headlineOf(d, row)
	if !ok {
		return Edit{}, ErrNoHeadline
	}
	begin, end, ok := propertyDrawer(d, h)
	if ok && !isPropertiesRow(rows[begin]) {
		ok = false // another drawer (:LOGBOOK:): the property drawer goes before it
		end = begin
	}

	var e Edit
	if !ok {
		if value == "" {
			return Edit{}, fmt.Errorf("No property %s", key)
		}
		e = Edit{Start: begin, End: begin, Rows: [][]byte{
			[]byte(":PROPERTIES:"), propertyLine(key, value), []byte(":END:"),
		}}
	} else {
		lines := copyRows(rows, begin+1, end)
		var out [][]byte
		found := false
		for _, l := range lines {
			if k, _, isProp := propertyOf(l); isProp && strings.EqualFold(k, key) {
				found = true
				if value != "" {
					out = append(out, propertyLine(k, value))
				}
				continue
			}
			out = append(out, l)
		}
		if !found {
			if value == "" {
				return Edit{}, fmt.Errorf("No property %s", key)
			}
			out = append(out, propertyLine(key, value))
		}
		if len(out) == 0 {
			e = Edit{Start: begin, End: end + 1} // an empty drawer goes
		} else {
			e = Edit{Start: begin + 1, End: end, Rows: out}
		}
	}

	e.CursorRow, e.CursorCol = row, col
	shift := len(e.Rows) - (e.End - e.Start)
	switch {
	case row >= e.End:
		e.CursorRow += shift
	case row >= e.Start: // in the drawer: to the headline
		e.CursorRow, e.CursorCol = h.Row, 0
	}
	return e, nil
}
