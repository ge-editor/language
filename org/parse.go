// Package org is the Org mode support of ge: a parser of the Org syntax,
// line by line, for the syntax colors, the outline (Sticky Scroll), the
// ranges that fold, and the commands of the Org mode.
//
// Org is a line oriented syntax: what a line is (a headline, a planning
// line, a drawer, a block, a list item, a table row, a keyword ...) is told
// by its beginning and by the lines around it, without a grammar. The parser
// classifies the lines in one pass; the objects in a line (emphasis, links,
// timestamps) are found in the line (highlight.go).
package org

import (
	"bytes"
	"strings"
)

// LineKind is what a line of an Org document is.
type LineKind int

const (
	LineText        LineKind = iota // a paragraph line, or a blank line
	LineHeadline                    // * Headline
	LinePlanning                    // SCHEDULED: / DEADLINE: / CLOSED: under a headline
	LineKeyword                     // #+TITLE: ...
	LineComment                     // # comment
	LineBlockBegin                  // #+BEGIN_SRC ...
	LineBlockEnd                    // #+END_SRC
	LineBlock                       // a line in a block
	LineDrawerBegin                 // :PROPERTIES: / :LOGBOOK: ...
	LineDrawerEnd                   // :END:
	LineProperty                    // :KEY: value, in a property drawer
	LineDrawer                      // a line in another drawer
	LineListItem                    // - item / 1. item
	LineTableRow                    // | a | b |
	LineTableRule                   // |---+---|
	LineFixedWidth                  // : fixed width
)

// Line is one line of a document.
type Line struct {
	Kind LineKind

	// Headline is the index of the headline in Doc.Headlines, for a
	// LineHeadline.
	Headline int

	// Blank is set for a line of blanks only.
	Blank bool
}

// Headline is a headline: "** TODO [#A] Title :tag1:tag2:".
type Headline struct {
	Row   int
	Level int // the number of stars

	// Keyword is the TODO keyword, "" if none; Done tells whether it is
	// one of the done keywords. KeywordCol is where it begins.
	Keyword    string
	Done       bool
	KeywordCol int

	// Priority is the letter of "[#A]", 0 if none; PriorityCol is where
	// the cookie begins.
	Priority    byte
	PriorityCol int

	// TitleStart and TitleEnd are the byte columns of the title.
	TitleStart, TitleEnd int

	// Tags are the tags; TagsCol is where ":tag1:tag2:" begins, -1 if
	// there are none.
	Tags    []string
	TagsCol int

	// End is the last row of the subtree: the row before the next
	// headline of the same or a higher level, or the last row.
	End int
}

// Doc is a parsed document.
type Doc struct {
	Lines     []Line
	Headlines []Headline

	// The TODO keywords of the document (#+TODO:), the default TODO and
	// DONE without one.
	Todo, Done []string

	// Startup is the value of #+STARTUP: (the words of all of them).
	Startup []string
}

// Parse parses the rows of a document (without their newlines).
func Parse(rows [][]byte) *Doc {
	d := &Doc{Lines: make([]Line, len(rows))}
	d.readSettings(rows)

	inBlock := ""  // the name of the open block ("SRC"), "" if none
	inDrawer := "" // the name of the open drawer, "" if none
	lastHeadline := -1

	for i, row := range rows {
		line := &d.Lines[i]
		line.Blank = len(bytes.TrimSpace(row)) == 0

		// A headline ends any block or drawer: they cannot hold one.
		if level := headlineLevel(row); level > 0 {
			inBlock, inDrawer = "", ""
			line.Kind = LineHeadline
			line.Headline = len(d.Headlines)
			d.Headlines = append(d.Headlines, d.parseHeadline(i, level, row))
			lastHeadline = i
			continue
		}

		trimmed := bytes.TrimLeft(row, " \t")

		if inBlock != "" {
			if name, ok := blockEnd(trimmed); ok && strings.EqualFold(name, inBlock) {
				line.Kind = LineBlockEnd
				inBlock = ""
			} else {
				line.Kind = LineBlock
			}
			continue
		}
		if inDrawer != "" {
			switch {
			case isDrawerEnd(trimmed):
				line.Kind = LineDrawerEnd
				inDrawer = ""
			case inDrawer == "PROPERTIES" && isPropertyLine(trimmed):
				line.Kind = LineProperty
			default:
				line.Kind = LineDrawer
			}
			continue
		}

		switch {
		case lastHeadline == i-1 && lastHeadline >= 0 && isPlanning(trimmed):
			line.Kind = LinePlanning
			lastHeadline = i // a property drawer may follow
		case isBlockBegin(trimmed):
			name, _ := blockBegin(trimmed)
			if hasBlockEnd(rows[i+1:], name) {
				line.Kind = LineBlockBegin
				inBlock = name
			} else {
				line.Kind = LineKeyword // an unclosed block is no block
			}
		case isDrawerBegin(trimmed):
			name := drawerName(trimmed)
			if hasDrawerEnd(rows[i+1:]) {
				line.Kind = LineDrawerBegin
				inDrawer = name
			}
		case bytes.HasPrefix(trimmed, []byte("#+")):
			line.Kind = LineKeyword
		case bytes.Equal(trimmed, []byte("#")) || bytes.HasPrefix(trimmed, []byte("# ")):
			line.Kind = LineComment
		case bytes.HasPrefix(trimmed, []byte("|-")):
			line.Kind = LineTableRule
		case bytes.HasPrefix(trimmed, []byte("|")):
			line.Kind = LineTableRow
		case bytes.Equal(trimmed, []byte(":")) || bytes.HasPrefix(trimmed, []byte(": ")):
			line.Kind = LineFixedWidth
		case ListBullet(row) > 0:
			line.Kind = LineListItem
		}
	}

	// The ends of the subtrees.
	for i := range d.Headlines {
		h := &d.Headlines[i]
		h.End = len(rows) - 1
		for _, n := range d.Headlines[i+1:] {
			if n.Level <= h.Level {
				h.End = n.Row - 1
				break
			}
		}
	}
	return d
}

// readSettings reads the in-buffer settings the parse depends on: #+TODO:
// (and #+SEQ_TODO:, #+TYP_TODO:) and #+STARTUP:.
func (d *Doc) readSettings(rows [][]byte) {
	for _, row := range rows {
		t := bytes.TrimLeft(row, " \t")
		if !bytes.HasPrefix(t, []byte("#+")) {
			continue
		}
		key, value, ok := bytes.Cut(t[2:], []byte(":"))
		if !ok {
			continue
		}
		switch strings.ToUpper(string(key)) {
		case "TODO", "SEQ_TODO", "TYP_TODO":
			todo, done := parseTodoKeywords(string(value))
			d.Todo = append(d.Todo, todo...)
			d.Done = append(d.Done, done...)
		case "STARTUP":
			d.Startup = append(d.Startup, strings.Fields(string(value))...)
		}
	}
	if len(d.Todo)+len(d.Done) == 0 {
		d.Todo, d.Done = []string{"TODO"}, []string{"DONE"}
	}
}

// parseTodoKeywords reads "TODO NEXT(n) | DONE(d!) CANCELED": the words
// before "|" are the TODO states, after it the done states. Without "|",
// the last word is the done state.
func parseTodoKeywords(s string) (todo, done []string) {
	strip := func(w string) string {
		if i := strings.IndexByte(w, '('); i > 0 {
			return w[:i]
		}
		return w
	}
	words := strings.Fields(s)
	bar := -1
	for i, w := range words {
		if w == "|" {
			bar = i
			break
		}
	}
	for i, w := range words {
		switch {
		case w == "|":
		case bar >= 0 && i > bar, bar < 0 && i == len(words)-1:
			done = append(done, strip(w))
		default:
			todo = append(todo, strip(w))
		}
	}
	return todo, done
}

// headlineLevel returns the number of stars of a headline row, 0 if row is
// not a headline: one or more stars at the beginning, then a space or a tab
// (or nothing).
func headlineLevel(row []byte) int {
	n := 0
	for n < len(row) && row[n] == '*' {
		n++
	}
	if n == 0 || (n < len(row) && row[n] != ' ' && row[n] != '\t') {
		return 0
	}
	return n
}

// IsHeadline reports whether row is a headline.
func IsHeadline(row []byte) bool {
	return headlineLevel(row) > 0
}

func (d *Doc) parseHeadline(rowIndex, level int, row []byte) Headline {
	h := Headline{Row: rowIndex, Level: level, TagsCol: -1, KeywordCol: -1, PriorityCol: -1}

	col := skipBlank(row, level)

	// The TODO keyword.
	if w := word(row, col); w != "" {
		switch {
		case contains(d.Todo, w):
			h.Keyword, h.KeywordCol = w, col
		case contains(d.Done, w):
			h.Keyword, h.KeywordCol, h.Done = w, col, true
		}
		if h.Keyword != "" {
			col = skipBlank(row, col+len(w))
		}
	}

	// The priority cookie.
	if col+4 <= len(row) && row[col] == '[' && row[col+1] == '#' && row[col+3] == ']' &&
		(col+4 == len(row) || row[col+4] == ' ' || row[col+4] == '\t') {
		h.Priority, h.PriorityCol = row[col+2], col
		col = skipBlank(row, col+4)
	}

	// The tags, at the end: ":a:b:" after a blank.
	end := len(bytes.TrimRight(row, " \t"))
	h.TitleStart, h.TitleEnd = col, end
	if end > col && row[end-1] == ':' {
		start := bytes.LastIndexAny(row[:end], " \t") + 1
		if start > col && row[start] == ':' && end-start >= 3 {
			tags := strings.Split(string(row[start+1:end-1]), ":")
			ok := true
			for _, t := range tags {
				if t == "" || !isTagName(t) {
					ok = false
					break
				}
			}
			if ok {
				h.Tags, h.TagsCol = tags, start
				h.TitleEnd = len(bytes.TrimRight(row[:start], " \t"))
			}
		}
	}
	if h.TitleEnd < h.TitleStart {
		h.TitleEnd = h.TitleStart
	}
	return h
}

// isTagName reports whether s is made of the characters of a tag: letters,
// digits, '_', '@', '#', '%'.
func isTagName(s string) bool {
	for _, r := range s {
		if !(isWordRune(r) || r == '@' || r == '#' || r == '%') {
			return false
		}
	}
	return true
}

// word returns the word (up to a blank) at col.
func word(row []byte, col int) string {
	end := col
	for end < len(row) && row[end] != ' ' && row[end] != '\t' {
		end++
	}
	return string(row[col:end])
}

func skipBlank(row []byte, col int) int {
	for col < len(row) && (row[col] == ' ' || row[col] == '\t') {
		col++
	}
	return col
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// isPlanning reports whether a line (without its indentation) is a planning
// line: it begins with SCHEDULED:, DEADLINE: or CLOSED:.
func isPlanning(t []byte) bool {
	for _, k := range []string{"SCHEDULED:", "DEADLINE:", "CLOSED:"} {
		if bytes.HasPrefix(t, []byte(k)) {
			return true
		}
	}
	return false
}

// PlanningKeywords are the keywords of a planning line.
var PlanningKeywords = []string{"SCHEDULED:", "DEADLINE:", "CLOSED:"}

func isBlockBegin(t []byte) bool {
	_, ok := blockBegin(t)
	return ok
}

// blockBegin returns the name of the block "#+BEGIN_NAME ..." begins.
func blockBegin(t []byte) (string, bool) {
	if len(t) < 9 || !strings.EqualFold(string(t[:8]), "#+BEGIN_") {
		return "", false
	}
	name := word(t, 8)
	return name, name != ""
}

// blockEnd returns the name of the block "#+END_NAME" ends.
func blockEnd(t []byte) (string, bool) {
	if len(t) < 7 || !strings.EqualFold(string(t[:6]), "#+END_") {
		return "", false
	}
	name := strings.TrimRight(string(t[6:]), " \t")
	return name, name != ""
}

func hasBlockEnd(rows [][]byte, name string) bool {
	for _, r := range rows {
		if headlineLevel(r) > 0 {
			return false
		}
		if n, ok := blockEnd(bytes.TrimLeft(r, " \t")); ok && strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// isDrawerBegin reports whether a line is ":NAME:" alone, not ":END:".
func isDrawerBegin(t []byte) bool {
	t = bytes.TrimRight(t, " \t")
	if len(t) < 3 || t[0] != ':' || t[len(t)-1] != ':' || isDrawerEnd(t) {
		return false
	}
	for _, r := range string(t[1 : len(t)-1]) {
		if !(isWordRune(r) || r == '-') {
			return false
		}
	}
	return true
}

func drawerName(t []byte) string {
	t = bytes.TrimRight(t, " \t")
	return strings.ToUpper(string(t[1 : len(t)-1]))
}

func isDrawerEnd(t []byte) bool {
	return strings.EqualFold(string(bytes.TrimRight(t, " \t")), ":END:")
}

func hasDrawerEnd(rows [][]byte) bool {
	for _, r := range rows {
		if headlineLevel(r) > 0 {
			return false
		}
		if isDrawerEnd(bytes.TrimLeft(r, " \t")) {
			return true
		}
	}
	return false
}

// isPropertyLine reports whether a line is ":KEY: value" (or ":KEY+:").
func isPropertyLine(t []byte) bool {
	if len(t) < 3 || t[0] != ':' {
		return false
	}
	i := bytes.IndexByte(t[1:], ':')
	if i <= 0 {
		return false
	}
	end := i + 2
	return end == len(t) || t[end] == ' ' || t[end] == '\t'
}

// PropertyKeyEnd returns the column after ":KEY:" of a property line, -1 if
// line is not one.
func PropertyKeyEnd(row []byte) int {
	t := bytes.TrimLeft(row, " \t")
	if !isPropertyLine(t) {
		return -1
	}
	return len(row) - len(t) + bytes.IndexByte(t[1:], ':') + 2
}

// ListBullet returns the column after the bullet and its blank of a list
// item row ("- ", "+ ", "1. ", "1) ", and "* " when indented), 0 if row is
// not a list item.
func ListBullet(row []byte) int {
	col := skipBlank(row, 0)
	if col >= len(row) {
		return 0
	}
	end := col
	switch c := row[col]; {
	case c == '-' || c == '+' || (c == '*' && col > 0):
		end = col + 1
	case c >= '0' && c <= '9':
		for end < len(row) && row[end] >= '0' && row[end] <= '9' {
			end++
		}
		if end >= len(row) || (row[end] != '.' && row[end] != ')') {
			return 0
		}
		end++
	default:
		return 0
	}
	if end == len(row) {
		return end
	}
	if row[end] != ' ' && row[end] != '\t' {
		return 0
	}
	return end + 1
}

func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f
}
