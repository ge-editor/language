package org

import (
	"testing"
)

func TestLinkAt(t *testing.T) {
	row := []byte(`See [[https://example.com][the site]] and [[*Tasks]], or https://go.dev/doc.`)
	for _, tc := range []struct {
		col          int
		target, desc string
		ok           bool
	}{
		{4, "https://example.com", "the site", true},
		{20, "https://example.com", "the site", true},
		{44, "*Tasks", "", true},
		{60, "https://go.dev/doc", "", true},
		{2, "", "", false},
	} {
		l, ok := LinkAt(row, tc.col)
		if ok != tc.ok || l.Target != tc.target || l.Desc != tc.desc {
			t.Errorf("col %d: %+v %v", tc.col, l, ok)
		}
	}
	l, _ := LinkAt([]byte(`[[file:a\[1\].org]]`), 3)
	if l.Target != "file:a[1].org" {
		t.Errorf("escaped: %q", l.Target)
	}
}

func TestResolveLink(t *testing.T) {
	for target, want := range map[string]LinkDest{
		"https://example.com":   {Kind: LinkExternal, URL: "https://example.com"},
		"mailto:a@example.com":  {Kind: LinkExternal, URL: "mailto:a@example.com"},
		"doi:10.1000/1":         {Kind: LinkExternal, URL: "https://doi.org/10.1000/1"},
		"file:notes.org::*Todo": {Kind: LinkFile, Path: "notes.org", Search: "*Todo"},
		"./a.txt::42":           {Kind: LinkFile, Path: "./a.txt", Search: "42"},
		"~/x.org":               {Kind: LinkFile, Path: "~/x.org"},
		"*Heading":              {Kind: LinkInternal, Search: "*Heading"},
		"#my-id":                {Kind: LinkInternal, Search: "#my-id"},
		"target":                {Kind: LinkInternal, Search: "target"},
	} {
		if got := ResolveLink(target); got != want {
			t.Errorf("%s: %+v", target, got)
		}
	}
}

func TestFindLinkTarget(t *testing.T) {
	rows := rowsOf(`#+NAME: fig1
text
* TODO [#A] Some   Tasks :x:
:PROPERTIES:
:CUSTOM_ID: tasks
:END:
here is <<the spot>>.
* Other`)
	for search, want := range map[string][2]int{
		"*Some Tasks": {2, 0},
		"*other":      {7, 0},
		"#tasks":      {2, 0},
		"the spot":    {6, 8},
		"fig1":        {0, 0},
		"Other":       {7, 0},
		"is <<":       {6, 5},
		"3":           {2, 0},
	} {
		r, c, err := FindLinkTarget(rows, search)
		if err != nil || r != want[0] || c != want[1] {
			t.Errorf("%q: %d,%d %v, want %v", search, r, c, err, want)
		}
	}
	for _, s := range []string{"*Nope", "#nope", "nowhere"} {
		if _, _, err := FindLinkTarget(rows, s); err != ErrLinkNotFound {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestSetLink(t *testing.T) {
	rows := rowsOf("ab cd")
	e, _ := SetLink(rows, 0, 3, "https://x.org", "X")
	if got := string(e.Rows[0]); got != "ab [[https://x.org][X]]cd" || e.CursorCol != 23 {
		t.Fatalf("insert: %q %d", got, e.CursorCol)
	}
	rows = [][]byte{e.Rows[0]}
	e, _ = SetLink(rows, 0, 6, "*Head", "")
	if got := string(e.Rows[0]); got != "ab [[*Head]]cd" {
		t.Fatalf("replace: %q", got)
	}
}

func TestConcealLinks(t *testing.T) {
	row := []byte("a [[https://x.org][X]] b [[*H]] c")
	got := ConcealLinks(row)
	want := [][2]int{{2, 19}, {20, 22}, {25, 27}, {29, 31}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v", got)
		}
	}
	var shown []byte
	for i, b := range row {
		hidden := false
		for _, r := range got {
			if r[0] <= i && i < r[1] {
				hidden = true
			}
		}
		if !hidden {
			shown = append(shown, b)
		}
	}
	if string(shown) != "a X b *H c" {
		t.Fatalf("shown %q", shown)
	}
	if ConcealLinks([]byte("no link")) != nil {
		t.Fatal("no link")
	}
}
