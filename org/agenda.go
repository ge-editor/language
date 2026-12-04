package org

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The agenda: the entries of Org files by date (ESC x org-agenda), and the
// open TODO entries (ESC x org-todo-list).

// Entry is a headline of an agenda file, with what the agenda needs of it.
type Entry struct {
	Path     string
	Row      int
	Level    int
	Keyword  string
	Done     bool
	Priority byte
	Title    string // without its markup
	Tags     []string

	Scheduled, Deadline *Timestamp
	Stamps              []Timestamp // the active timestamps of the headline and its text
}

// Entries returns the headlines of a document with their dates.
func Entries(path string, rows [][]byte) []Entry {
	d := Parse(rows)
	var out []Entry
	for k, h := range d.Headlines {
		e := Entry{
			Path: path, Row: h.Row, Level: h.Level,
			Keyword: h.Keyword, Done: h.Done, Priority: h.Priority,
			// The title without its timestamps: the agenda shows the date.
			Title: strings.Join(strings.Fields(activeStampRe.ReplaceAllString(string(rows[h.Row][h.TitleStart:h.TitleEnd]), "")), " "),
			Tags:  h.Tags,
		}
		bodyEnd := h.End
		if k+1 < len(d.Headlines) && d.Headlines[k+1].Row <= h.End {
			bodyEnd = d.Headlines[k+1].Row - 1
		}
		for r := h.Row; r <= bodyEnd; r++ {
			l := d.Lines[r]
			switch l.Kind {
			case LinePlanning:
				for _, it := range parsePlanning(rows[r]) {
					ts, err := ParseTimestamp(it.stamp)
					if err != nil || !ts.Active {
						continue
					}
					switch it.keyword {
					case "SCHEDULED":
						e.Scheduled = &ts
					case "DEADLINE":
						e.Deadline = &ts
					}
				}
				continue
			case LineBlock, LineBlockBegin, LineBlockEnd, LineComment, LineDrawer, LineProperty, LineDrawerBegin, LineDrawerEnd:
				continue
			}
			for _, m := range activeStampRe.FindAllIndex(rows[r], -1) {
				if ts, err := ParseTimestamp(string(rows[r][m[0]:m[1]])); err == nil {
					e.Stamps = append(e.Stamps, ts)
				}
			}
		}
		out = append(out, e)
	}
	return out
}

var activeStampRe = regexp.MustCompile(`<\d{4}-\d{2}-\d{2}[^<>\n]*>`)

// AgendaItem is a line of the agenda.
type AgendaItem struct {
	Day   time.Time // the day it is shown on
	Kind  string    // "Scheduled:", "Deadline:", "In 3 d.:", "2 d. ago:", "Sched. 2x:", "" (a timestamp)
	Time  string    // "10:00", "" for none
	Entry *Entry
	rank  int // the order of the kinds on a day
}

// WarningDays is how many days before a deadline it is shown on today
// (Org's org-deadline-warning-days), unless its timestamp says "-Nd".
const WarningDays = 14

// Agenda returns the items of the days [from, from+days) for entries:
// the timestamps, SCHEDULED and DEADLINE on their days (repeaters "+1w"
// repeated), and on today the deadlines that come within their warning
// days, and what is late (an undone scheduled or deadline entry). The items
// are sorted by day, then late and deadline items first, then by time.
func Agenda(entries []Entry, from time.Time, days int, today time.Time) []AgendaItem {
	from = dayOf(from)
	today = dayOf(today)
	until := from.AddDate(0, 0, days)
	var out []AgendaItem
	add := func(day time.Time, kind string, ts *Timestamp, e *Entry, rank int) {
		it := AgendaItem{Day: day, Kind: kind, Entry: e, rank: rank}
		if ts != nil && ts.HasTime {
			it.Time = ts.Date.Format("15:04")
		}
		out = append(out, it)
	}
	inRange := func(d time.Time) bool { return !d.Before(from) && d.Before(until) }

	for i := range entries {
		e := &entries[i]
		for k := range e.Stamps {
			ts := &e.Stamps[k]
			for _, d := range occurrences(*ts, from, until) {
				add(d, "", ts, e, 3)
			}
		}
		if s := e.Scheduled; s != nil {
			for _, d := range occurrences(*s, from, until) {
				add(d, "Scheduled:", s, e, 2)
			}
			if sd := dayOf(s.Date); !e.Done && sd.Before(today) && inRange(today) {
				n := daysBetween(sd, today)
				add(today, fmt.Sprintf("Sched.%2dx:", n), s, e, 1)
			}
		}
		if dl := e.Deadline; dl != nil {
			for _, d := range occurrences(*dl, from, until) {
				add(d, "Deadline:", dl, e, 0)
			}
			dd := dayOf(dl.Date)
			if !e.Done && inRange(today) {
				n := daysBetween(today, dd)
				warn := warningDays(dl.Rest)
				switch {
				case n < 0:
					add(today, fmt.Sprintf("%2d d. ago:", -n), dl, e, 0)
				case n > 0 && n <= warn:
					add(today, fmt.Sprintf("In %2d d.:", n), dl, e, 0)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.Day.Equal(b.Day) {
			return a.Day.Before(b.Day)
		}
		if (a.Time == "") != (b.Time == "") {
			return a.Time != "" // the timed items first, by time
		}
		if a.Time != b.Time {
			return a.Time < b.Time
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.Entry.Priority != 0 && (b.Entry.Priority == 0 || a.Entry.Priority < b.Entry.Priority)
	})
	return out
}

// daysBetween is the number of days from a to b (negative when b is
// before a); a day of a change of summer time counts as one.
func daysBetween(a, b time.Time) int {
	return int(math.Round(b.Sub(a).Hours() / 24))
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

var repeaterRe = regexp.MustCompile(`(?:^|\s)(?:\+\+|\.\+|\+)(\d+)([dwmy])`)
var warningRe = regexp.MustCompile(`(?:^|\s)--?(\d+)([dwmy])`)

// occurrences returns the days of ts in [from, until): its day, and the
// days its repeater (+1w, ++1w, .+1w) gives.
func occurrences(ts Timestamp, from, until time.Time) []time.Time {
	d := dayOf(ts.Date)
	m := repeaterRe.FindStringSubmatch(ts.Rest)
	if m == nil {
		if !d.Before(from) && d.Before(until) {
			return []time.Time{d}
		}
		return nil
	}
	n, _ := strconv.Atoi(m[1])
	if n <= 0 {
		return nil
	}
	step := func(t time.Time) time.Time {
		switch m[2] {
		case "d":
			return t.AddDate(0, 0, n)
		case "w":
			return t.AddDate(0, 0, 7*n)
		case "m":
			return t.AddDate(0, n, 0)
		}
		return t.AddDate(n, 0, 0)
	}
	var out []time.Time
	for i := 0; i < 10000 && d.Before(until); i++ {
		if !d.Before(from) {
			out = append(out, d)
		}
		d = step(d)
	}
	return out
}

// warningDays is the warning period of a deadline: "-3d" in its timestamp,
// else WarningDays.
func warningDays(rest string) int {
	m := warningRe.FindStringSubmatch(rest)
	if m == nil {
		return WarningDays
	}
	n, _ := strconv.Atoi(m[1])
	switch m[2] {
	case "w":
		n *= 7
	case "m":
		n *= 30
	case "y":
		n *= 365
	}
	return n
}

// TodoList returns the entries with a TODO keyword that is not done, in the
// order of the files.
func TodoList(entries []Entry) []*Entry {
	var out []*Entry
	for i := range entries {
		if entries[i].Keyword != "" && !entries[i].Done {
			out = append(out, &entries[i])
		}
	}
	return out
}

// Line writes an entry as a line of the agenda: "TODO [#A] Title :tags:".
func (e *Entry) Line() string {
	var b strings.Builder
	if e.Keyword != "" {
		b.WriteString(e.Keyword + " ")
	}
	if e.Priority != 0 {
		b.WriteString("[#" + string(e.Priority) + "] ")
	}
	b.WriteString(e.Title)
	if len(e.Tags) > 0 {
		b.WriteString("  :" + strings.Join(e.Tags, ":") + ":")
	}
	return b.String()
}
