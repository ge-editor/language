package org

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Links: "[[target]]", "[[target][description]]", and plain URLs.

// Link is a link in a row.
type Link struct {
	Target, Desc string
	Start, End   int // the columns of the whole link [Start, End)
}

var plainURLRe = regexp.MustCompile(`(?:https?|ftp|mailto):[^\s<>\[\]"]+`)

// LinkAt returns the link of row that col is in: a bracket link, else a
// plain URL.
func LinkAt(row []byte, col int) (Link, bool) {
	for at := 0; at < len(row); {
		i := bytes.Index(row[at:], []byte("[["))
		if i < 0 {
			break
		}
		start := at + i
		j := bytes.Index(row[start:], []byte("]]"))
		if j < 0 {
			break
		}
		end := start + j + 2
		if start <= col && col < end {
			inner := string(row[start+2 : end-2])
			l := Link{Target: inner, Start: start, End: end}
			if t, d, ok := strings.Cut(inner, "]["); ok {
				l.Target, l.Desc = t, d
			}
			l.Target = unescapeLink(l.Target)
			return l, true
		}
		at = end
	}
	for _, m := range plainURLRe.FindAllIndex(row, -1) {
		end := m[1]
		for end > m[0] && bytes.IndexByte([]byte(".,;:!?)'"), row[end-1]) >= 0 {
			end-- // the punctuation after a URL is not a part of it
		}
		if m[0] <= col && col < end {
			return Link{Target: string(row[m[0]:end]), Start: m[0], End: end}, true
		}
	}
	return Link{}, false
}

// ConcealLinks is the syntax.Concealer of Org: of "[[target][description]]"
// only the description is shown, of "[[target]]" the target (Org's
// descriptive links). A row without "[[" costs one search.
func ConcealLinks(row []byte) [][2]int {
	if bytes.Index(row, []byte("[[")) < 0 {
		return nil
	}
	var out [][2]int
	for at := 0; at < len(row); {
		i := bytes.Index(row[at:], []byte("[["))
		if i < 0 {
			break
		}
		start := at + i
		j := bytes.Index(row[start:], []byte("]]"))
		if j < 0 {
			break
		}
		end := start + j + 2
		if k := bytes.Index(row[start:end], []byte("][")); k >= 0 {
			out = append(out, [2]int{start, start + k + 2}, [2]int{end - 2, end})
		} else {
			out = append(out, [2]int{start, start + 2}, [2]int{end - 2, end})
		}
		at = end
	}
	return out
}

// unescapeLink undoes the escapes of a link target: "\[" "\]" "\\".
func unescapeLink(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '[' || s[i+1] == ']' || s[i+1] == '\\') {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// escapeLink escapes the brackets of a link target.
func escapeLink(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)
	return r.Replace(s)
}

// LinkKind is what a link points to.
type LinkKind int

const (
	LinkInternal LinkKind = iota // a place in this document
	LinkFile                     // a file, maybe a place in it
	LinkExternal                 // a URL, opened by the system
)

// LinkDest is where a link points to.
type LinkDest struct {
	Kind LinkKind

	// URL of LinkExternal, Path of LinkFile (as written: relative to the
	// directory of the document), Search of LinkInternal and LinkFile
	// ("" for none: the file itself).
	URL, Path, Search string
}

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// ResolveLink tells where target points to.
//
//	file:notes.org::*Heading   ./notes.org   /tmp/a.txt::42   ~/x.org
//	https://... mailto:... doi:10.1000/1
//	*Heading   #custom-id   target   (in this document)
func ResolveLink(target string) LinkDest {
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "file:") {
		t = strings.TrimPrefix(t, "file:")
		path, search, _ := strings.Cut(t, "::")
		return LinkDest{Kind: LinkFile, Path: path, Search: search}
	}
	for _, p := range []string{"/", "./", "../", "~/"} {
		if strings.HasPrefix(t, p) {
			path, search, _ := strings.Cut(t, "::")
			return LinkDest{Kind: LinkFile, Path: path, Search: search}
		}
	}
	if strings.HasPrefix(t, "doi:") {
		return LinkDest{Kind: LinkExternal, URL: "https://doi.org/" + strings.TrimPrefix(t, "doi:")}
	}
	if schemeRe.MatchString(t) {
		return LinkDest{Kind: LinkExternal, URL: t}
	}
	return LinkDest{Kind: LinkInternal, Search: t}
}

// ErrLinkNotFound: nothing in the document matches the target of a link.
var ErrLinkNotFound = errors.New("No match for the link")

// FindLinkTarget returns the place a search of a link points to in rows:
//
//	*Heading     the headline with that title (without the TODO keyword, the
//	             priority and the tags)
//	#custom-id   the headline whose CUSTOM_ID property is custom-id
//	123          the line 123 (a file link)
//	target       <<target>>, then "#+NAME: target", then the headline
//	             titled target, then the first line with the text
//
// The comparisons ignore case and repeated blanks.
func FindLinkTarget(rows [][]byte, search string) (row, col int, err error) {
	search = strings.TrimSpace(search)
	if search == "" {
		return 0, 0, nil
	}
	d := Parse(rows)
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	headline := func(title string) (int, bool) {
		for _, h := range d.Headlines {
			if norm(string(rows[h.Row][h.TitleStart:h.TitleEnd])) == norm(title) {
				return h.Row, true
			}
		}
		return 0, false
	}

	switch {
	case strings.HasPrefix(search, "*"):
		if r, ok := headline(search[1:]); ok {
			return r, 0, nil
		}
		return 0, 0, ErrLinkNotFound
	case strings.HasPrefix(search, "#"):
		id := search[1:]
		for _, h := range d.Headlines {
			props, _ := Properties(rows, h.Row)
			for _, p := range props {
				if strings.EqualFold(p[0], "CUSTOM_ID") && p[1] == id {
					return h.Row, 0, nil
				}
			}
		}
		return 0, 0, ErrLinkNotFound
	}
	if n, err := strconv.Atoi(search); err == nil {
		return min(max(n-1, 0), max(len(rows)-1, 0)), 0, nil
	}

	want := norm(search)
	for i, r := range rows { // <<target>>
		lower := bytes.ToLower(r)
		if j := bytes.Index(lower, []byte("<<"+want+">>")); j >= 0 {
			return i, j, nil
		}
	}
	for i, l := range d.Lines { // #+NAME:
		if l.Kind != LineKeyword {
			continue
		}
		t := bytes.TrimLeft(rows[i], " \t")
		if k, v, ok := bytes.Cut(t[2:], []byte(":")); ok && strings.EqualFold(string(k), "NAME") && norm(string(v)) == want {
			return i, 0, nil
		}
	}
	if r, ok := headline(search); ok {
		return r, 0, nil
	}
	for i, r := range rows {
		if j := strings.Index(strings.ToLower(string(r)), strings.ToLower(search)); j >= 0 {
			return i, j, nil
		}
	}
	return 0, 0, ErrLinkNotFound
}

// LinkText writes a link: "[[target][desc]]", or "[[target]]" without a
// description.
func LinkText(target, desc string) string {
	if desc == "" {
		return "[[" + escapeLink(target) + "]]"
	}
	return "[[" + escapeLink(target) + "][" + desc + "]]"
}

// SetLink puts a link to target with desc at the cursor: in place of the
// link the cursor is on, or inserted at the cursor (C-c C-l). The cursor
// goes after it.
func SetLink(rows [][]byte, row, col int, target, desc string) (Edit, error) {
	if row < 0 || row >= len(rows) {
		return Edit{}, errors.New("No row")
	}
	line := rows[row]
	start, end := col, col
	if l, ok := LinkAt(line, col); ok {
		start, end = l.Start, l.End
	}
	start, end = min(start, len(line)), min(end, len(line))
	text := LinkText(target, desc)
	out := append(append(append([]byte(nil), line[:start]...), text...), line[end:]...)
	return Edit{
		Start: row, End: row + 1, Rows: [][]byte{out},
		CursorRow: row, CursorCol: start + len(text),
		Moves: []Move{{From: row, To: row, Count: 1}},
	}, nil
}
