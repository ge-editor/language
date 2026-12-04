package org

import (
	"bytes"
	"fmt"
	"html"
	"path"
	"strings"
	"unicode"
)

// Export: the document as Markdown (GitHub flavored: tables, task lists,
// ~~strike-through~~) or as an HTML page.
//
// What is exported, as Org does by default: the headlines with their TODO
// keywords (and the tags, in HTML), the text, lists, tables, blocks, fixed
// width lines, links and emphasis. Left out: comments, the planning lines,
// the drawers (the properties too), #+ keywords other than TITLE, AUTHOR and
// DATE, the subtrees tagged :noexport:, the headlines that begin with
// COMMENT, and the blocks of #+BEGIN_COMMENT and of #+BEGIN_EXPORT for
// another format.

// Format is an export format.
type Format int

const (
	Markdown Format = iota
	HTML
)

// Ext returns the file extension of the format.
func (f Format) Ext() string {
	if f == HTML {
		return ".html"
	}
	return ".md"
}

// Export writes the document rows in format f.
func Export(rows [][]byte, f Format) []byte {
	x := &exporter{rows: rows, d: Parse(rows), f: f}
	x.items = Items(x.d, rows)
	x.opts = readOptions(x.d, rows)
	x.meta()
	x.plan()
	x.body()
	return x.finish()
}

type exporter struct {
	rows  [][]byte
	d     *Doc
	f     Format
	items []Item

	title, author, date string
	shift               int // levels added to the headlines (1 under a title)

	opts  exportOptions
	skip  []bool                  // the rows that are not exported
	heads map[int]*exportHeadline // the exported headlines, by row

	out bytes.Buffer
}

// meta reads #+TITLE:, #+AUTHOR:, #+DATE:.
func (x *exporter) meta() {
	for i, l := range x.d.Lines {
		if l.Kind != LineKeyword {
			continue
		}
		t := bytes.TrimLeft(x.rows[i], " \t")
		k, v, ok := bytes.Cut(t[2:], []byte(":"))
		if !ok {
			continue
		}
		val := strings.TrimSpace(string(v))
		switch strings.ToUpper(string(k)) {
		case "TITLE":
			x.title = val
		case "AUTHOR":
			x.author = val
		case "DATE":
			x.date = val
		}
	}
	if !x.opts.title {
		x.title = ""
	}
	if x.title != "" {
		x.shift = 1
	}
}

// slug makes an anchor of a title, as GitHub does: lower case, blanks to
// "-", no punctuation.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// plainText is the text of s without its markup.
func (x *exporter) plainText(s string) string {
	var b strings.Builder
	for _, t := range tokenize(s, x.opts.emphasis) {
		if t.kind == tokLink {
			if t.desc != "" {
				b.WriteString(t.desc)
			} else {
				b.WriteString(t.target)
			}
			continue
		}
		if t.inner != nil {
			for _, in := range t.inner {
				b.WriteString(in.text)
			}
			continue
		}
		b.WriteString(t.text)
	}
	return b.String()
}

// ---- Blocks ----

func (x *exporter) body() {
	rows, d := x.rows, x.d
	for i := 0; i < len(rows); i++ {
		if x.skip[i] {
			continue
		}
		l := d.Lines[i]
		switch l.Kind {
		case LineHeadline:
			x.headline(x.heads[i])

		case LinePlanning:
			if x.opts.planning {
				x.paragraph([]string{strings.TrimSpace(string(rows[i]))})
			}

		case LineDrawerBegin:
			end := i + 1
			for end < len(rows) && d.Lines[end].Kind != LineDrawerEnd {
				end++
			}
			if x.opts.props && isPropertiesRow(rows[i]) {
				var lines []string
				for _, r := range rows[i+1 : min(end, len(rows))] {
					lines = append(lines, strings.TrimSpace(string(r)))
				}
				x.code("", lines)
			}
			i = end // the drawer is left out (but the properties)

		case LineComment, LineDrawerEnd, LineDrawer, LineProperty:
			// left out

		case LineKeyword:
			// #+TITLE and friends went to meta; the others are settings

		case LineBlockBegin:
			i = x.block(i)

		case LineFixedWidth:
			var lines []string
			for ; i < len(rows) && d.Lines[i].Kind == LineFixedWidth; i++ {
				t := strings.TrimLeft(string(rows[i]), " \t")
				lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(t, ":"), " "))
			}
			i--
			x.code("", lines)

		case LineTableRow, LineTableRule:
			start := i
			for i < len(rows) && IsTableRow(rows[i]) {
				i++
			}
			x.table(start, i)
			i--

		case LineListItem:
			i = x.list(i)

		default:
			if blank(rows[i]) {
				continue
			}
			if isHRule(rows[i]) {
				x.hrule()
				continue
			}
			var lines []string
			for ; i < len(rows) && d.Lines[i].Kind == LineText && !blank(rows[i]) && !isHRule(rows[i]); i++ {
				lines = append(lines, strings.TrimSpace(string(rows[i])))
			}
			i--
			x.paragraph(lines)
		}
	}
}

// isHRule reports whether row is a horizontal rule: five dashes or more.
func isHRule(row []byte) bool {
	t := bytes.TrimSpace(row)
	return len(t) >= 5 && len(bytes.Trim(t, "-")) == 0
}

// headline writes a headline: its number, TODO keyword, priority, title
// and tags, as the options say. A headline deeper than H is a list item.
func (x *exporter) headline(eh *exportHeadline) {
	if eh == nil {
		return
	}
	h, o := eh.h, x.opts
	text := x.inline(eh.title)
	md := x.f == Markdown

	var pre strings.Builder
	if eh.number != "" {
		pre.WriteString(eh.number + " ")
	}
	if o.todo && h.Keyword != "" {
		if md {
			pre.WriteString(h.Keyword + " ")
		} else {
			class := "todo"
			if h.Done {
				class = "done"
			}
			fmt.Fprintf(&pre, "<span class=\"%s\">%s</span> ", class, html.EscapeString(h.Keyword))
		}
	}
	if o.pri && h.Priority != 0 {
		if md {
			pre.WriteString(`\[#` + string(h.Priority) + `\] `)
		} else {
			fmt.Fprintf(&pre, "<span class=\"priority\">[#%c]</span> ", h.Priority)
		}
	}
	var tags strings.Builder
	if o.tags && len(h.Tags) > 0 {
		if md {
			tags.WriteString(" `:" + strings.Join(h.Tags, ":") + ":`")
		} else {
			for _, t := range h.Tags {
				fmt.Fprintf(&tags, " <span class=\"tag\">%s</span>", html.EscapeString(t))
			}
		}
	}

	if eh.item {
		if md {
			fmt.Fprintf(&x.out, "- **%s%s**%s\n\n", pre.String(), text, tags.String())
		} else {
			fmt.Fprintf(&x.out, "<ul>\n<li id=\"%s\"><b>%s%s</b>%s</li>\n</ul>\n", html.EscapeString(eh.id), pre.String(), text, tags.String())
		}
		return
	}
	level := min(h.Level+x.shift, 6)
	if md {
		fmt.Fprintf(&x.out, "%s %s%s%s\n\n", strings.Repeat("#", level), pre.String(), text, tags.String())
		return
	}
	fmt.Fprintf(&x.out, "<h%d id=\"%s\">%s%s%s</h%d>\n", level, html.EscapeString(eh.id), pre.String(), text, tags.String(), level)
}

func (x *exporter) paragraph(lines []string) {
	text := strings.TrimSpace(x.inline(strings.Join(lines, "\n")))
	if text == "" {
		return
	}
	if x.f == Markdown {
		x.out.WriteString(text + "\n\n")
		return
	}
	x.out.WriteString("<p>" + text + "</p>\n")
}

func (x *exporter) hrule() {
	if x.f == Markdown {
		x.out.WriteString("---\n\n")
		return
	}
	x.out.WriteString("<hr>\n")
}

func (x *exporter) code(lang string, lines []string) {
	if x.f == Markdown {
		fence := "```"
		for _, l := range lines {
			for strings.Contains(l, fence) {
				fence += "`"
			}
		}
		fmt.Fprintf(&x.out, "%s%s\n%s\n%s\n\n", fence, lang, strings.Join(lines, "\n"), fence)
		return
	}
	class := ""
	if lang != "" {
		class = fmt.Sprintf(" class=\"language-%s\"", html.EscapeString(lang))
	}
	fmt.Fprintf(&x.out, "<pre><code%s>%s</code></pre>\n", class, html.EscapeString(strings.Join(lines, "\n")))
}

// block exports the block that begins at row i; it returns its last row.
func (x *exporter) block(i int) int {
	t := bytes.TrimLeft(x.rows[i], " \t")
	name, _ := blockBegin(t)
	args := strings.Fields(string(t[8+len(name):]))
	end := i + 1
	for end < len(x.rows) && x.d.Lines[end].Kind != LineBlockEnd {
		end++
	}
	// The lines, with the indentation of the block taken away and ","
	// before "*" and "#+" (Org's escape) removed.
	_, base := indentOf(x.rows[i])
	var lines []string
	for _, r := range x.rows[i+1 : min(end, len(x.rows))] {
		_, at := indentOf(r)
		s := string(r[min(at, base):])
		if strings.HasPrefix(s, ",*") || strings.HasPrefix(s, ",#+") {
			s = s[1:]
		}
		lines = append(lines, s)
	}

	switch strings.ToUpper(name) {
	case "SRC":
		lang := ""
		if len(args) > 0 {
			lang = args[0]
		}
		x.code(lang, lines)
	case "EXAMPLE":
		x.code("", lines)
	case "QUOTE":
		text := x.inline(strings.Join(trimLines(lines), "\n"))
		if x.f == Markdown {
			x.out.WriteString("> " + strings.ReplaceAll(text, "\n", "\n> ") + "\n\n")
		} else {
			x.out.WriteString("<blockquote><p>" + text + "</p></blockquote>\n")
		}
	case "EXPORT":
		backend := ""
		if len(args) > 0 {
			backend = strings.ToLower(args[0])
		}
		if (backend == "html" && x.f == HTML) || ((backend == "markdown" || backend == "md") && x.f == Markdown) {
			x.out.WriteString(strings.Join(lines, "\n") + "\n\n")
		}
	case "COMMENT":
	default: // CENTER, VERSE, ...: the text
		if len(trimLines(lines)) > 0 {
			x.paragraph(trimLines(lines))
		}
	}
	return end
}

func trimLines(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// table exports the table rows [start, end). The rows before the first rule
// are the header (Markdown needs one: without a rule, the first row is).
func (x *exporter) table(start, end int) {
	var data [][]string
	header := 0
	for r := start; r < end; r++ {
		t := bytes.TrimLeft(x.rows[r], " \t")
		if isRule(t) {
			if header == 0 && len(data) > 0 {
				header = len(data)
			}
			continue
		}
		c := cells(t)
		for i := range c {
			c[i] = x.inline(c[i])
		}
		data = append(data, c)
	}
	if len(data) == 0 {
		return
	}
	ncols := 0
	for _, c := range data {
		ncols = max(ncols, len(c))
	}
	for i := range data {
		for len(data[i]) < ncols {
			data[i] = append(data[i], "")
		}
	}

	if x.f == Markdown {
		if header == 0 {
			header = 1
		}
		row := func(c []string) {
			for i := range c {
				c[i] = strings.ReplaceAll(c[i], "|", `\|`)
			}
			x.out.WriteString("| " + strings.Join(c, " | ") + " |\n")
		}
		for i, c := range data {
			row(c)
			if i == header-1 {
				x.out.WriteString("|" + strings.Repeat(" --- |", ncols) + "\n")
			}
		}
		x.out.WriteString("\n")
		return
	}
	x.out.WriteString("<table>\n")
	for i, c := range data {
		tag := "td"
		if i < header {
			tag = "th"
		}
		if i == 0 && header > 0 {
			x.out.WriteString("<thead>\n")
		}
		if i == header {
			x.out.WriteString("<tbody>\n")
		}
		x.out.WriteString("<tr>")
		for _, s := range c {
			fmt.Fprintf(&x.out, "<%s>%s</%s>", tag, s, tag)
		}
		x.out.WriteString("</tr>\n")
		if i == header-1 {
			x.out.WriteString("</thead>\n")
		}
	}
	x.out.WriteString("</tbody>\n</table>\n")
}

// list exports the list whose first item is on row i; it returns the last
// row of the list.
func (x *exporter) list(i int) int {
	first := -1
	for k, it := range x.items {
		if it.Row == i {
			first = k
			break
		}
	}
	if first < 0 {
		return i
	}
	sib := siblings(x.items, x.rows, first)
	x.listOf(sib, 0)
	return x.items[sib[len(sib)-1]].End
}

// listOf exports the items sib (one list), nested by depth.
func (x *exporter) listOf(sib []int, depth int) {
	isOrdered := ordered(x.items[sib[0]].Bullet)
	indent := strings.Repeat("  ", depth)
	if x.f == HTML {
		if isOrdered {
			x.out.WriteString("<ol>\n")
		} else {
			x.out.WriteString("<ul>\n")
		}
	}
	for n, k := range sib {
		it := x.items[k]
		// The text of the item: its first line after the bullet and the
		// checkbox, and the lines up to its first child.
		textStart := it.TextCol
		if it.Checkbox != 0 {
			textStart = min(it.CheckCol+4, len(x.rows[it.Row]))
		}
		lines := []string{strings.TrimSpace(string(x.rows[it.Row][min(textStart, len(x.rows[it.Row])):]))}
		var children []int
		for j := k + 1; j < len(x.items) && x.items[j].Row <= it.End; j++ {
			if x.items[j].Parent == k {
				children = append(children, j)
			}
		}
		last := it.End
		if len(children) > 0 {
			last = x.items[children[0]].Row - 1
		}
		for r := it.Row + 1; r <= last; r++ {
			if !blank(x.rows[r]) {
				lines = append(lines, strings.TrimSpace(string(x.rows[r])))
			}
		}
		text := strings.Join(lines, " ")

		// A description item: "term :: description".
		term := ""
		if !isOrdered {
			if t, desc, ok := strings.Cut(text, " :: "); ok {
				term, text = t, desc
			}
		}

		if x.f == Markdown {
			bullet := "-"
			if isOrdered {
				bullet = fmt.Sprintf("%d.", n+1)
			}
			box := ""
			switch it.Checkbox {
			case ' ', '-':
				box = "[ ] "
			case 'X':
				box = "[x] "
			}
			body := x.inline(text)
			if term != "" {
				body = "**" + x.inline(term) + "**: " + body
			}
			fmt.Fprintf(&x.out, "%s%s %s%s\n", indent, bullet, box, body)
		} else {
			x.out.WriteString("<li>")
			switch it.Checkbox {
			case ' ':
				x.out.WriteString("<code>[&#xa0;]</code> ")
			case '-':
				x.out.WriteString("<code>[-]</code> ")
			case 'X':
				x.out.WriteString("<code>[X]</code> ")
			}
			if term != "" {
				x.out.WriteString("<b>" + x.inline(term) + "</b>: ")
			}
			x.out.WriteString(x.inline(text))
		}
		if len(children) > 0 {
			if x.f == HTML {
				x.out.WriteString("\n")
			}
			x.listOf(siblings(x.items, x.rows, children[0]), depth+1)
		}
		if x.f == HTML {
			x.out.WriteString("</li>\n")
		}
	}
	if x.f == HTML {
		if isOrdered {
			x.out.WriteString("</ol>\n")
		} else {
			x.out.WriteString("</ul>\n")
		}
	} else if depth == 0 {
		x.out.WriteString("\n")
	}
}

// finish writes the title and wraps an HTML page.
func (x *exporter) finish() []byte {
	body := x.toc() + strings.TrimRight(x.out.String(), "\n") + "\n"
	if !x.opts.author {
		x.author = ""
	}
	if !x.opts.date {
		x.date = ""
	}
	if x.f == Markdown {
		head := ""
		if x.title != "" {
			head = "# " + x.inline(x.title) + "\n\n"
		}
		if x.author != "" || x.date != "" {
			head += escapeMarkdown(strings.TrimSpace(x.author+" "+x.date)) + "\n\n"
		}
		return []byte(head + body)
	}
	title := x.title
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", html.EscapeString(x.plainText(title)))
	b.WriteString("<style>\n.todo{color:#c00;font-weight:bold}.done{color:#080;font-weight:bold}\n" +
		".tag{font-size:smaller;color:#666;font-family:monospace}\n" +
		"table{border-collapse:collapse}th,td{border:1px solid #ccc;padding:2px 6px}\n</style>\n")
	b.WriteString("</head>\n<body>\n")
	if title != "" {
		fmt.Fprintf(&b, "<h1 class=\"title\">%s</h1>\n", x.inline(title))
	}
	if x.author != "" || x.date != "" {
		fmt.Fprintf(&b, "<p class=\"author\">%s</p>\n", html.EscapeString(strings.TrimSpace(x.author+" "+x.date)))
	}
	b.WriteString(body)
	b.WriteString("</body>\n</html>\n")
	return []byte(b.String())
}

// ---- Inline ----

type tokKind int

const (
	tokText tokKind = iota
	tokBold
	tokItalic
	tokUnderline
	tokVerbatim
	tokCode
	tokStrike
	tokLink
	tokTarget // <<target>>
)

type token struct {
	kind         tokKind
	text         string  // text, verbatim, code, target
	inner        []token // bold, italic, underline, strike
	target, desc string  // link
}

// tokenize splits a line of text into its objects: links, <<targets>>,
// emphasis (the rules of highlight.go) and text.
func tokenize(s string, emphasis bool) []token {
	var out []token
	b := []byte(s)
	text := 0 // the beginning of the text not yet put in a token
	flush := func(to int) {
		if to > text {
			out = append(out, token{kind: tokText, text: s[text:to]})
		}
	}
	marks := map[byte]tokKind{'*': tokBold, '/': tokItalic, '_': tokUnderline, '=': tokVerbatim, '~': tokCode, '+': tokStrike}
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '[' && i+1 < len(b) && b[i+1] == '[':
			if l, ok := LinkAt(b, i); ok && l.Start == i {
				flush(i)
				out = append(out, token{kind: tokLink, target: l.Target, desc: l.Desc})
				i = l.End - 1
				text = l.End
			}
		case b[i] == '<' && i+1 < len(b) && b[i+1] == '<':
			if j := strings.Index(s[i:], ">>"); j > 2 {
				flush(i)
				out = append(out, token{kind: tokTarget, text: s[i+2 : i+j]})
				i += j + 1
				text = i + 1
			}
		case b[i] == 'h' || b[i] == 'm' || b[i] == 'f':
			if i == 0 || !isWordByte(b[i-1]) {
				if m := plainURLRe.Find(b[i:]); m != nil && bytes.HasPrefix(b[i:], m) {
					end := i + len(m)
					for end > i && bytes.IndexByte([]byte(".,;:!?)'"), b[end-1]) >= 0 {
						end--
					}
					flush(i)
					out = append(out, token{kind: tokLink, target: s[i:end]})
					i = end - 1
					text = end
				}
			}
		default:
			kind, ok := marks[b[i]]
			if !ok || !emphasis || !emphasisStart(b, i) {
				continue
			}
			end := emphasisEnd(b, i)
			if end < 0 {
				continue
			}
			flush(i)
			inner := s[i+1 : end]
			t := token{kind: kind, text: inner}
			if kind != tokVerbatim && kind != tokCode {
				t.inner = tokenize(inner, emphasis)
			}
			out = append(out, t)
			i = end
			text = end + 1
		}
	}
	flush(len(b))
	return out
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c > 0x7f
}

// emphasisStart reports whether the marker at b[i] can begin emphasis.
func emphasisStart(b []byte, i int) bool {
	if i > 0 {
		p := b[i-1]
		if !(p == ' ' || p == '\t' || p == '\n' || bytes.IndexByte([]byte(`-({'"`), p) >= 0) {
			return false
		}
	}
	return i+1 < len(b) && b[i+1] != ' ' && b[i+1] != '\t' && b[i+1] != '\n'
}

// emphasisEnd returns the index of the marker that closes the emphasis
// begun at b[i], -1 if none (on the same line).
func emphasisEnd(b []byte, i int) int {
	m := b[i]
	for j := i + 2; j < len(b); j++ {
		if b[j] == '\n' {
			return -1
		}
		if b[j] != m || b[j-1] == ' ' || b[j-1] == '\t' {
			continue
		}
		if j+1 == len(b) || bytes.IndexByte([]byte(" \t\n-.,;:!?')}[\"\\"), b[j+1]) >= 0 {
			return j
		}
	}
	return -1
}

// The markup of the emphasis, open and close.
var (
	markdownEmphasis = map[tokKind][2]string{
		tokBold: {"**", "**"}, tokItalic: {"*", "*"}, tokUnderline: {"<u>", "</u>"}, tokStrike: {"~~", "~~"},
	}
	htmlEmphasis = map[tokKind][2]string{
		tokBold: {"<b>", "</b>"}, tokItalic: {"<i>", "</i>"},
		tokUnderline: {`<span style="text-decoration:underline">`, "</span>"}, tokStrike: {"<del>", "</del>"},
	}
)

// inline writes text with its objects in the format.
func (x *exporter) inline(s string) string {
	var b strings.Builder
	x.writeTokens(&b, tokenize(s, x.opts.emphasis))
	return b.String()
}

func (x *exporter) writeTokens(b *strings.Builder, toks []token) {
	md := x.f == Markdown
	for _, t := range toks {
		switch t.kind {
		case tokText:
			if md {
				b.WriteString(escapeMarkdown(t.text))
			} else {
				b.WriteString(html.EscapeString(t.text))
			}
		case tokVerbatim, tokCode:
			if md {
				fence := "`"
				for strings.Contains(t.text, fence) {
					fence += "`"
				}
				b.WriteString(fence + t.text + fence)
			} else {
				b.WriteString("<code>" + html.EscapeString(t.text) + "</code>")
			}
		case tokBold, tokItalic, tokUnderline, tokStrike:
			tags := htmlEmphasis[t.kind]
			if md {
				tags = markdownEmphasis[t.kind]
			}
			b.WriteString(tags[0])
			x.writeTokens(b, t.inner)
			b.WriteString(tags[1])
		case tokTarget:
			if !md {
				fmt.Fprintf(b, "<a id=\"%s\"></a>", html.EscapeString(slug(t.text)))
			}
		case tokLink:
			x.writeLink(b, t)
		}
	}
}

// writeLink writes a link: to an image (a link to a picture without a
// description), to a URL, to a file (an Org file becomes the exported
// file), or to a place of the document (an anchor).
func (x *exporter) writeLink(b *strings.Builder, t token) {
	md := x.f == Markdown
	dest := ResolveLink(t.target)
	href := ""
	switch dest.Kind {
	case LinkExternal:
		href = dest.URL
	case LinkFile:
		p := dest.Path
		if strings.EqualFold(path.Ext(p), ".org") {
			p = strings.TrimSuffix(p, path.Ext(p)) + x.f.Ext()
		}
		href = p
		if dest.Search != "" {
			href += "#" + x.anchorOf(dest.Search)
		}
	case LinkInternal:
		href = "#" + x.anchorOf(dest.Search)
	}

	ext := strings.ToLower(path.Ext(strings.TrimPrefix(t.target, "file:")))
	isImage := t.desc == "" && (ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".svg" || ext == ".webp")
	// The text of the link: its description, with its markup; without
	// one, the target as plain text (a URL in it is no new link).
	var inner strings.Builder
	if t.desc != "" {
		x.writeTokens(&inner, tokenize(t.desc, x.opts.emphasis))
	} else {
		plain := t.target
		if dest.Kind == LinkInternal {
			plain = strings.TrimLeft(dest.Search, "*#")
		}
		x.writeTokens(&inner, []token{{kind: tokText, text: plain}})
	}

	if md {
		switch {
		case isImage:
			fmt.Fprintf(b, "![](%s)", href)
		case t.desc == "" && dest.Kind == LinkExternal:
			fmt.Fprintf(b, "<%s>", href)
		default:
			fmt.Fprintf(b, "[%s](%s)", inner.String(), strings.ReplaceAll(href, " ", "%20"))
		}
		return
	}
	if isImage {
		fmt.Fprintf(b, "<img src=\"%s\" alt=\"\">", html.EscapeString(href))
		return
	}
	fmt.Fprintf(b, "<a href=\"%s\">%s</a>", html.EscapeString(href), inner.String())
}

// anchorOf returns the anchor a search of a link points to: a headline's,
// a CUSTOM_ID, a <<target>>.
func (x *exporter) anchorOf(search string) string {
	if strings.HasPrefix(search, "#") {
		// The headline of that CUSTOM_ID has an anchor of its own in
		// Markdown.
		if row, _, err := FindLinkTarget(x.rows, search); err == nil {
			if eh, ok := x.heads[row]; ok {
				return eh.id
			}
		}
		return search[1:]
	}
	if row, _, err := FindLinkTarget(x.rows, search); err == nil {
		if eh, ok := x.heads[row]; ok {
			return eh.id
		}
	}
	return slug(strings.TrimPrefix(search, "*"))
}

// escapeMarkdown escapes what Markdown would read as markup in text.
func escapeMarkdown(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\', '*', '`':
			b.WriteByte('\\')
		case '<':
			// Only what could begin an HTML tag or an autolink.
			if i+1 < len(s) && (unicode.IsLetter(rune(s[i+1])) || s[i+1] == '/' || s[i+1] == '!') {
				b.WriteByte('\\')
			}
		case ']':
			// "[x](y)" would be a link; "[1/2]" is none.
			if i+1 < len(s) && s[i+1] == '(' {
				b.WriteByte('\\')
			}
		case '_':
			// In a word (snake_case) it is no markup.
			if !(i > 0 && isWordByte(s[i-1]) && i+1 < len(s) && isWordByte(s[i+1])) {
				b.WriteByte('\\')
			}
		case '#':
			if i == 0 {
				b.WriteByte('\\')
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}
