package org

import (
	"bytes"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/theme"
)

// The colors are theme.CodeColors["org.*"]; a key the theme does not have is
// not colored.
func color(key string) (tcell.Style, bool) {
	s, ok := theme.CodeColors[key]
	return s, ok
}

// lineColors paints the bytes of one line with color keys ("" is none), and
// turns them into spans.
type lineColors struct {
	keys []string
}

func (c *lineColors) paint(from, to int, key string) {
	from, to = max(from, 0), min(to, len(c.keys))
	for i := from; i < to; i++ {
		c.keys[i] = key
	}
}

// spans appends the spans of the line row to out: the runs of the same key.
func (c *lineColors) spans(row int, out []highlight.Span) []highlight.Span {
	start := 0
	for i := 1; i <= len(c.keys); i++ {
		if i < len(c.keys) && c.keys[i] == c.keys[start] {
			continue
		}
		if key := c.keys[start]; key != "" {
			if style, ok := color(key); ok {
				out = append(out, highlight.Span{
					Start:         editbuffer.RowsPos{RowIndex: row, ColIndex: start},
					End:           editbuffer.RowsPos{RowIndex: row, ColIndex: i},
					Color:         style,
					ColorIfActive: style,
				})
			}
		}
		start = i
	}
	return out
}

// headlineKey is the color of the title of a headline of level.
func headlineKey(level int) string {
	return [...]string{"org.level1", "org.level2", "org.level3", "org.level4"}[(level-1)%4]
}

// Spans returns the highlight spans of a document, sorted and not
// overlapping.
func Spans(d *Doc, rows [][]byte) []highlight.Span {
	var out []highlight.Span
	c := &lineColors{}
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}
		if cap(c.keys) < len(row) {
			c.keys = make([]string, len(row))
		}
		c.keys = c.keys[:len(row)]
		clear(c.keys)

		l := d.Lines[i]
		switch l.Kind {
		case LineHeadline:
			h := d.Headlines[l.Headline]
			key := headlineKey(h.Level)
			c.paint(0, len(row), key)
			inline(c, row, h.TitleStart, h.TitleEnd)
			if h.Keyword != "" {
				k := "org.todo"
				if h.Done {
					k = "org.done"
				}
				c.paint(h.KeywordCol, h.KeywordCol+len(h.Keyword), k)
			}
			if h.Priority != 0 {
				c.paint(h.PriorityCol, h.PriorityCol+4, "org.priority")
			}
			if h.TagsCol >= 0 {
				c.paint(h.TagsCol, len(bytes.TrimRight(row, " \t")), "org.tag")
			}
		case LinePlanning:
			for _, k := range PlanningKeywords {
				for at := 0; ; {
					j := bytes.Index(row[at:], []byte(k))
					if j < 0 {
						break
					}
					c.paint(at+j, at+j+len(k), "org.special")
					at += j + len(k)
				}
			}
			timestamps(c, row, 0, len(row))
		case LineKeyword, LineBlockBegin, LineBlockEnd:
			c.paint(0, len(row), "org.meta")
			if l.Kind == LineKeyword {
				if colon := bytes.IndexByte(row, ':'); colon >= 0 {
					c.paint(colon+1, len(row), "org.meta.value")
				}
			}
		case LineBlock:
			c.paint(0, len(row), "org.block")
		case LineComment:
			c.paint(0, len(row), "org.comment")
		case LineDrawerBegin, LineDrawerEnd:
			c.paint(0, len(row), "org.drawer")
		case LineProperty:
			end := PropertyKeyEnd(row)
			c.paint(0, end, "org.property")
			inline(c, row, end, len(row))
		case LineDrawer:
			inline(c, row, 0, len(row))
		case LineTableRow, LineTableRule:
			c.paint(0, len(row), "org.table")
			if l.Kind == LineTableRow {
				// The cells: the objects in them.
				inline(c, row, 0, len(row))
				for j, b := range row {
					if b == '|' {
						c.paint(j, j+1, "org.table")
					}
				}
			}
		case LineFixedWidth:
			c.paint(0, len(row), "org.block")
		case LineListItem:
			b := ListBullet(row)
			c.paint(0, b, "org.list")
			at := b
			if b+3 <= len(row) && row[b] == '[' && row[b+2] == ']' && (row[b+1] == ' ' || row[b+1] == 'X' || row[b+1] == 'x' || row[b+1] == '-') {
				c.paint(b, b+3, "org.checkbox")
				at = b + 3
			}
			inline(c, row, at, len(row))
		default:
			inline(c, row, 0, len(row))
		}
		out = c.spans(i, out)
	}
	return out
}

// inline paints the objects in row[from:to]: links, timestamps and emphasis.
func inline(c *lineColors, row []byte, from, to int) {
	emphasis(c, row, from, to)
	timestamps(c, row, from, to)
	links(c, row, from, to)
}

// links paints "[[target]]" and "[[target][description]]", and plain URLs.
func links(c *lineColors, row []byte, from, to int) {
	for at := from; at < to; {
		j := bytes.Index(row[at:to], []byte("[["))
		if j < 0 {
			break
		}
		start := at + j
		end := bytes.Index(row[start:to], []byte("]]"))
		if end < 0 {
			break
		}
		end += start + 2
		c.paint(start, end, "org.link")
		at = end
	}
	// <<target>>: the place a link to "target" goes.
	for at := from; at < to; {
		j := bytes.Index(row[at:to], []byte("<<"))
		if j < 0 {
			break
		}
		start := at + j
		end := bytes.Index(row[start:to], []byte(">>"))
		if end < 0 {
			break
		}
		end += start + 2
		c.paint(start, end, "org.link")
		at = end
	}
	for _, scheme := range []string{"https://", "http://"} {
		for at := from; at < to; {
			j := bytes.Index(row[at:to], []byte(scheme))
			if j < 0 {
				break
			}
			start := at + j
			end := start
			for end < to && row[end] > ' ' && row[end] != ']' && row[end] != '>' {
				end++
			}
			if c.keys[start] != "org.link" {
				c.paint(start, end, "org.link")
			}
			at = end
		}
	}
}

// timestamps paints "<2026-12-03 Thu>", "[2026-12-03 Thu 10:00]" and the
// ranges of them.
func timestamps(c *lineColors, row []byte, from, to int) {
	for i := from; i < to; i++ {
		open := row[i]
		if open != '<' && open != '[' {
			continue
		}
		if end := timestampEnd(row[:to], i); end > 0 {
			c.paint(i, end, "org.date")
			i = end - 1
		}
	}
}

// timestampEnd returns the end of the timestamp at row[i] ("<YYYY-MM-DD"
// ... ">"), 0 if there is none.
func timestampEnd(row []byte, i int) int {
	if i+12 > len(row) {
		return 0
	}
	d := row[i+1:]
	for k, ch := range []byte("dddd-dd-dd") {
		if ch == 'd' && (d[k] < '0' || d[k] > '9') || ch == '-' && d[k] != '-' {
			return 0
		}
	}
	closeCh := byte('>')
	if row[i] == '[' {
		closeCh = ']'
	}
	j := bytes.IndexByte(row[i+11:], closeCh)
	if j < 0 {
		return 0
	}
	if nl := bytes.IndexAny(row[i+11:i+11+j], "<["); nl >= 0 {
		return 0
	}
	return i + 11 + j + 1
}

// emphasis paints *bold*, /italic/, _underline_, =verbatim=, ~code~ and
// +strike-through+: a marker after the beginning, a blank or one of -({'",
// text that does not begin or end with a blank, the same marker before the
// end, a blank or one of -.,;:!?')}["\.
func emphasis(c *lineColors, row []byte, from, to int) {
	keys := map[byte]string{
		'*': "org.bold", '/': "org.italic", '_': "org.underline",
		'=': "org.verbatim", '~': "org.code", '+': "org.strike",
	}
	pre := func(i int) bool {
		if i == from {
			return true
		}
		b := row[i-1]
		return b == ' ' || b == '\t' || bytes.IndexByte([]byte(`-({'"`), b) >= 0
	}
	post := func(i int) bool {
		if i >= to {
			return true
		}
		b := row[i]
		return b == ' ' || b == '\t' || bytes.IndexByte([]byte(`-.,;:!?')}["\`), b) >= 0
	}
	for i := from; i < to; i++ {
		key, ok := keys[row[i]]
		if !ok || !pre(i) || i+2 >= to+1 || i+1 >= to || row[i+1] == ' ' || row[i+1] == '\t' {
			continue
		}
		m := row[i]
		for j := i + 2; j < to; j++ {
			if row[j] != m || row[j-1] == ' ' || row[j-1] == '\t' || !post(j+1) {
				continue
			}
			c.paint(i, j+1, key)
			i = j
			break
		}
	}
}
