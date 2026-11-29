//go:build cts

package treesitter

import (
	"context"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func javaScriptSpans(t *testing.T, src string) ([]highlight.Span, []syntax.Scope) {
	t.Helper()
	p := NewJavaScriptParser()
	defer p.Close()
	p.Parse(context.Background(), []byte(src))
	var scopes []syntax.Scope
	if o, ok := p.(syntax.OutlineProvider); ok {
		scopes = append(scopes, o.Outline()...)
	}
	return append([]highlight.Span(nil), p.Spans()...), scopes
}

// colorAt is the color of the span that covers (row, col), if there is one.
func colorAt(spans []highlight.Span, row, col int) (tcell.Style, bool) {
	for _, s := range spans {
		after := s.Start.RowIndex < row || (s.Start.RowIndex == row && s.Start.ColIndex <= col)
		before := row < s.End.RowIndex || (row == s.End.RowIndex && col < s.End.ColIndex)
		if after && before {
			return s.Color, true
		}
	}
	return tcell.StyleDefault, false
}

func TestJavaScriptRegistered(t *testing.T) {
	// The mode is "JavaScript"; the registry is case-insensitive.
	if _, ok := syntax.Lookup("JavaScript"); !ok {
		t.Fatal("no parser is registered for JavaScript")
	}
}

func TestJavaScriptSpans(t *testing.T) {
	spans, _ := javaScriptSpans(t, "const s = \"a\"; // c\n")
	keyword := theme.CodeColors["const"]
	str := theme.CodeColors["string"]
	comment := theme.CodeColors["comment"]

	for _, c := range []struct {
		name     string
		row, col int
		want     tcell.Style
	}{
		{"const", 0, 0, keyword},
		{"string", 0, 11, str},
		{"comment", 0, 17, comment},
	} {
		got, ok := colorAt(spans, c.row, c.col)
		if !ok || got != c.want {
			t.Errorf("%s at %d:%d: got %v (colored=%v), want %v", c.name, c.row, c.col, got, ok, c.want)
		}
	}
	if _, ok := colorAt(spans, 0, 6); ok { // the identifier s
		t.Error("an identifier is colored")
	}
}

func TestJavaScriptTemplateStringKeepsCodeUncolored(t *testing.T) {
	// 0         1
	// 0123456789012345678
	// const a = `x${b}y`;
	spans, _ := javaScriptSpans(t, "const a = `x${b}y`;\n")
	str := theme.CodeColors["string"]

	for col, want := range map[int]bool{
		10: true,  // the opening backtick
		11: true,  // x
		14: false, // b, the code of the substitution
		16: true,  // y, after the substitution
		17: true,  // the closing backtick
	} {
		got, ok := colorAt(spans, 0, col)
		if ok != want || (ok && got != str) {
			t.Errorf("col %d: colored=%v (%v), want colored=%v as a string", col, ok, got, want)
		}
	}
}

func TestJavaScriptSubstitutionCodeIsColored(t *testing.T) {
	// const a = `${this}`;   (this is a keyword, in the substitution)
	spans, _ := javaScriptSpans(t, "const a = `${this}`;\n")
	got, ok := colorAt(spans, 0, 13)
	if !ok || got != theme.CodeColors["this"] {
		t.Errorf("this in a substitution: got %v (colored=%v)", got, ok)
	}
}

func TestJavaScriptOutline(t *testing.T) {
	src := "function f() {\n  return 1\n}\n\nclass A {\n  m() {\n    return 2\n  }\n}\n"
	_, scopes := javaScriptSpans(t, src)
	// f (rows 0-2), class A (rows 4-8); the method m is inside A, on a row of
	// its own (5-7).
	want := []syntax.Scope{{HeaderRow: 0, EndRow: 2}, {HeaderRow: 4, EndRow: 8}, {HeaderRow: 5, EndRow: 7}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}
