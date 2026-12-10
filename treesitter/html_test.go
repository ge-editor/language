//go:build cts

package treesitter

import (
	"context"
	"testing"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func htmlSpans(t *testing.T, src string) ([]highlight.Span, []syntax.Scope) {
	t.Helper()
	p := NewHTMLParser()
	defer p.Close()
	p.Parse(context.Background(), []byte(src))
	var scopes []syntax.Scope
	if o, ok := p.(syntax.OutlineProvider); ok {
		scopes = append(scopes, o.Outline()...)
	}
	return append([]highlight.Span(nil), p.Spans()...), scopes
}

func TestHTMLRegistered(t *testing.T) {
	// The mode is "HTML"; the registry is case-insensitive.
	if _, ok := syntax.Lookup("HTML"); !ok {
		t.Fatal("no parser is registered for HTML")
	}
}

func TestHTMLSpans(t *testing.T) {
	// 0         1         2         3
	// 0123456789012345678901234567890123456
	// <p class="x">a &amp; b</p><!-- c -->
	spans, _ := htmlSpans(t, "<p class=\"x\">a &amp; b</p><!-- c -->\n")
	for _, c := range []struct {
		name string
		col  int
		key  string
	}{
		{"<", 0, "html.<"},
		{"tag", 1, "html.tag_name"},
		{"attribute", 3, "html.attribute_name"},
		{"value", 10, "html.quoted_attribute_value"},
		{">", 12, "html.>"},
		{"entity", 15, "html.entity"},
		{"end tag", 24, "html.tag_name"},
		{"comment", 30, "html.comment"},
	} {
		got, ok := colorAt(spans, 0, c.col)
		if want := theme.CodeColors[c.key]; !ok || got != want {
			t.Errorf("%s at %d: got %v (colored=%v), want %v", c.name, c.col, got, ok, want)
		}
	}
	if _, ok := colorAt(spans, 0, 13); ok { // the text a
		t.Error("the text is colored")
	}
}

func TestHTMLScriptIsJavaScript(t *testing.T) {
	// row 1: "  const a = 1;" -- const at columns 2-6 of the file.
	src := "<script>\n  const a = 1;\n</script>\n<script>const b = 2;</script>\n<script type=\"text/template\">const c</script>\n"
	spans, _ := htmlSpans(t, src)
	keyword := theme.CodeColors["const"]

	if got, ok := colorAt(spans, 1, 2); !ok || got != keyword {
		t.Errorf("const of the script: got %v (colored=%v)", got, ok)
	}
	if _, ok := colorAt(spans, 1, 8); ok { // the identifier a
		t.Error("an identifier of the script is colored")
	}
	// On the row of the start tag: shifted by its columns.
	if got, ok := colorAt(spans, 3, 8); !ok || got != keyword {
		t.Errorf("const after <script>: got %v (colored=%v)", got, ok)
	}
	// The tags of the script are HTML.
	if got, ok := colorAt(spans, 0, 1); !ok || got != theme.CodeColors["html.tag_name"] {
		t.Errorf("tag of the script: got %v (colored=%v)", got, ok)
	}
	// Not JavaScript.
	if _, ok := colorAt(spans, 4, 30); ok {
		t.Error("a template script is colored as JavaScript")
	}
}

func TestHTMLStyleIsCSS(t *testing.T) {
	// row 1: "  p { color: red; }" -- p at column 2, color at 6 of the file.
	src := "<style>\n  p { color: red; }\n</style>\n<style>a{}</style>\n<style type=\"text/x-scss\">p{}</style>\n"
	spans, _ := htmlSpans(t, src)

	if got, ok := colorAt(spans, 1, 2); !ok || got != theme.CodeColors["css.tag_name"] {
		t.Errorf("tag of the style: got %v (colored=%v)", got, ok)
	}
	if got, ok := colorAt(spans, 1, 6); !ok || got != theme.CodeColors["css.property_name"] {
		t.Errorf("property of the style: got %v (colored=%v)", got, ok)
	}
	// On the row of the start tag: shifted by its columns.
	if got, ok := colorAt(spans, 3, 7); !ok || got != theme.CodeColors["css.tag_name"] {
		t.Errorf("a after <style>: got %v (colored=%v)", got, ok)
	}
	// The tags of the style are HTML.
	if got, ok := colorAt(spans, 0, 1); !ok || got != theme.CodeColors["html.tag_name"] {
		t.Errorf("tag of the style element: got %v (colored=%v)", got, ok)
	}
	// Not CSS.
	if _, ok := colorAt(spans, 4, 26); ok { // p
		t.Error("a SCSS style is colored as CSS")
	}
}

func TestHTMLOutline(t *testing.T) {
	src := "<html>\n<body>\n<div>\n</div>\n</body>\n</html>\n"
	_, scopes := htmlSpans(t, src)
	want := []syntax.Scope{{HeaderRow: 0, EndRow: 5}, {HeaderRow: 1, EndRow: 4}, {HeaderRow: 2, EndRow: 3}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}

func TestIsJavaScriptType(t *testing.T) {
	for typ, want := range map[string]bool{
		"":                               true,
		"module":                         true,
		"text/javascript":                true,
		"TEXT/JavaScript; charset=utf-8": true,
		"application/ld+json":            false,
		"text/template":                  false,
		"importmap":                      false,
	} {
		if got := isJavaScriptType(typ); got != want {
			t.Errorf("isJavaScriptType(%q) = %v, want %v", typ, got, want)
		}
	}
}

func TestFlattenSpansKeepsTouchingSpans(t *testing.T) {
	pos := func(c int) editbuffer.RowsPos { return editbuffer.RowsPos{ColIndex: c} }
	a := theme.CodeColors["html.<"]
	b := theme.CodeColors["html.tag_name"]
	c := theme.CodeColors["html.comment"]
	got := flattenSpans([]highlight.Span{
		{Start: pos(0), End: pos(1), Color: a},
		{Start: pos(1), End: pos(2), Color: b}, // touches the one before
		{Start: pos(2), End: pos(2), Color: c}, // empty
		{Start: pos(3), End: pos(9), Color: c},
		{Start: pos(4), End: pos(5), Color: b}, // inside the one before
	})
	want := []struct{ start, end int }{{0, 1}, {1, 2}, {3, 4}, {4, 5}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, w := range want {
		if got[i].Start.ColIndex != w.start || got[i].End.ColIndex != w.end {
			t.Errorf("span %d = %d-%d, want %d-%d", i, got[i].Start.ColIndex, got[i].End.ColIndex, w.start, w.end)
		}
	}
}
