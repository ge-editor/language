package org

import (
	"bytes"
	"fmt"
	"html"
	"strconv"
	"strings"
)

// The export settings of a document: #+OPTIONS:, #+SELECT_TAGS:,
// #+EXCLUDE_TAGS:, with the defaults of Org.
//
//	toc:t / nil / N    a table of contents (of the levels 1 to N)     t
//	num:t / nil / N    numbers before the headlines (of the levels 1 to N)  t
//	H:N                the levels exported as headlines; deeper ones are
//	                   list items                                     3
//	todo:t / nil       the TODO keywords                              t
//	tags:t / nil / not-in-toc   the tags                              t
//	pri:t / nil        the priorities                                 nil
//	p:t / nil          the planning lines (SCHEDULED ...)             nil
//	prop:t / nil       the property drawers                           nil
//	author:, date:, title:   the author, the date, the title          t
//	*:t / nil          emphasis (*bold* ...) is markup                t
//
// #+SELECT_TAGS: (default "export"): when a headline has one of them, only
// the subtrees of such headlines are exported (with the headlines above
// them). #+EXCLUDE_TAGS: (default "noexport"): the subtrees of the
// headlines that have one of them are not.
type exportOptions struct {
	toc, num, h                                               int // depths; 0 for none
	todo, pri, planning, props, author, date, title, emphasis bool

	tags bool

	selectTags, excludeTags []string
}

func readOptions(d *Doc, rows [][]byte) exportOptions {
	o := exportOptions{
		toc: -1, num: -1, h: 3,
		todo: true, tags: true,
		author: true, date: true, title: true, emphasis: true,
		selectTags: []string{"export"}, excludeTags: []string{"noexport"},
	}
	var selectSet, excludeSet bool
	for i, l := range d.Lines {
		if l.Kind != LineKeyword {
			continue
		}
		t := bytes.TrimLeft(rows[i], " \t")
		k, v, ok := bytes.Cut(t[2:], []byte(":"))
		if !ok {
			continue
		}
		switch strings.ToUpper(string(k)) {
		case "OPTIONS":
			for _, w := range strings.Fields(string(v)) {
				name, val, ok := strings.Cut(w, ":")
				if ok {
					o.set(name, val)
				}
			}
		case "SELECT_TAGS":
			if !selectSet {
				o.selectTags, selectSet = nil, true
			}
			o.selectTags = append(o.selectTags, strings.FieldsFunc(string(v), tagSep)...)
		case "EXCLUDE_TAGS":
			if !excludeSet {
				o.excludeTags, excludeSet = nil, true
			}
			o.excludeTags = append(o.excludeTags, strings.FieldsFunc(string(v), tagSep)...)
		}
	}
	// toc:t and num:t mean all the exported levels.
	if o.toc < 0 {
		o.toc = o.h
	}
	if o.num < 0 {
		o.num = o.h
	}
	o.toc, o.num = min(o.toc, o.h), min(o.num, o.h)
	return o
}

func tagSep(r rune) bool { return r == ' ' || r == ':' || r == '\t' }

// set reads one option.
func (o *exportOptions) set(name, val string) {
	b := val != "nil"
	depth := func() int {
		if n, err := strconv.Atoi(val); err == nil {
			return max(n, 0)
		}
		if b {
			return -1 // t: all
		}
		return 0
	}
	switch name {
	case "toc":
		o.toc = depth()
	case "num":
		o.num = depth()
	case "H":
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			o.h = n
		}
	case "todo":
		o.todo = b
	case "tags":
		o.tags = b // not-in-toc: tags, and the table of contents has none
	case "pri":
		o.pri = b
	case "p":
		o.planning = b
	case "prop":
		o.props = b
	case "author":
		o.author = b
	case "date":
		o.date = b
	case "title":
		o.title = b
	case "*":
		o.emphasis = b
	}
}

// exportHeadline is what the export makes of a headline.
type exportHeadline struct {
	h      Headline
	title  string // the title, with its markup
	number string // "1.2", "" for none
	id     string // its anchor
	item   bool   // deeper than H: a list item
	text   string // the headline as plain text (the TOC, the Markdown anchors)
}

// plan decides which rows are exported (skip) and makes the headlines:
// their numbers and anchors.
func (x *exporter) plan() {
	o := x.opts
	n := len(x.rows)
	x.skip = make([]bool, n)
	x.heads = map[int]*exportHeadline{}

	hasTag := func(h Headline, tags []string) bool {
		for _, t := range h.Tags {
			if contains(tags, t) {
				return true
			}
		}
		return false
	}

	// SELECT_TAGS: when some headline has one, the rest goes.
	selected := make([]bool, n)
	anySelected := false
	for _, h := range x.d.Headlines {
		if hasTag(h, o.selectTags) {
			anySelected = true
			for r := h.Row; r <= h.End; r++ {
				selected[r] = true
			}
		}
	}
	if anySelected {
		for r := range x.skip {
			x.skip[r] = !selected[r]
		}
		// The headlines above a selected subtree stay, without their text.
		for _, h := range x.d.Headlines {
			if !selected[h.Row] {
				for r := h.Row + 1; r <= h.End; r++ {
					if selected[r] {
						x.skip[h.Row] = false
						break
					}
				}
			}
		}
	}
	for _, h := range x.d.Headlines {
		title := string(x.rows[h.Row][h.TitleStart:h.TitleEnd])
		if hasTag(h, o.excludeTags) || strings.HasPrefix(title, "COMMENT") {
			for r := h.Row; r <= h.End; r++ {
				x.skip[r] = true
			}
		}
	}

	// Numbers and anchors.
	counters := make([]int, 0, 8)
	used := map[string]int{}
	unique := func(id string) string {
		if k := used[id]; k > 0 {
			used[id]++
			return id + "-" + strconv.Itoa(k)
		}
		used[id] = 1
		return id
	}
	for _, h := range x.d.Headlines {
		if x.skip[h.Row] {
			continue
		}
		eh := &exportHeadline{h: h, title: string(x.rows[h.Row][h.TitleStart:h.TitleEnd])}
		eh.item = h.Level > o.h
		if !eh.item && h.Level <= o.num {
			for len(counters) < h.Level {
				counters = append(counters, 0)
			}
			counters = counters[:h.Level]
			counters[h.Level-1]++
			parts := make([]string, h.Level)
			for i, c := range counters {
				parts[i] = strconv.Itoa(c)
			}
			eh.number = strings.Join(parts, ".")
		}

		// The plain text of the headline as it is written.
		var words []string
		if eh.number != "" {
			words = append(words, eh.number)
		}
		if o.todo && h.Keyword != "" {
			words = append(words, h.Keyword)
		}
		if o.pri && h.Priority != 0 {
			words = append(words, "[#"+string(h.Priority)+"]")
		}
		words = append(words, x.plainText(eh.title))
		eh.text = strings.Join(words, " ")

		// HTML: the CUSTOM_ID, else the title. Markdown has no ids of its
		// own: GitHub makes them from the text of the headline as written.
		id := ""
		if x.f == HTML {
			if props, _ := Properties(x.rows, h.Row); props != nil {
				for _, p := range props {
					if strings.EqualFold(p[0], "CUSTOM_ID") {
						id = p[1]
					}
				}
			}
			if id == "" {
				id = slug(x.plainText(eh.title))
			}
		} else {
			text := eh.text
			if o.tags && len(h.Tags) > 0 {
				text += " " + strings.Join(h.Tags, " ")
			}
			id = slug(text)
		}
		eh.id = unique(id)
		x.heads[h.Row] = eh
	}
}

// toc writes the table of contents: the headlines of the levels 1 to
// opts.toc, as nested lists of links.
func (x *exporter) toc() string {
	if x.opts.toc <= 0 {
		return ""
	}
	var entries []*exportHeadline
	for _, h := range x.d.Headlines {
		if eh, ok := x.heads[h.Row]; ok && !eh.item && h.Level <= x.opts.toc {
			entries = append(entries, eh)
		}
	}
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	if x.f == Markdown {
		b.WriteString("## Table of Contents\n\n")
		for _, eh := range entries {
			fmt.Fprintf(&b, "%s- [%s](#%s)\n", strings.Repeat("  ", eh.h.Level-1), escapeMarkdown(eh.text), eh.id)
		}
		b.WriteString("\n")
		return b.String()
	}
	b.WriteString("<nav id=\"table-of-contents\">\n<h2>Table of Contents</h2>\n")
	depth := 0
	for _, eh := range entries {
		for depth < eh.h.Level {
			b.WriteString("<ul>\n")
			depth++
		}
		for depth > eh.h.Level {
			b.WriteString("</ul>\n")
			depth--
		}
		fmt.Fprintf(&b, "<li><a href=\"#%s\">%s</a></li>\n", html.EscapeString(eh.id), html.EscapeString(eh.text))
	}
	for ; depth > 0; depth-- {
		b.WriteString("</ul>\n")
	}
	b.WriteString("</nav>\n")
	return b.String()
}
