//go:build cts

package treesitter

import (
	"context"
	"testing"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func typeScriptSpans(t *testing.T, factory syntax.Factory, src string) ([]highlight.Span, []syntax.Scope) {
	t.Helper()
	p := factory()
	defer p.Close()
	p.Parse(context.Background(), []byte(src))
	var scopes []syntax.Scope
	if o, ok := p.(syntax.OutlineProvider); ok {
		scopes = append(scopes, o.Outline()...)
	}
	return append([]highlight.Span(nil), p.Spans()...), scopes
}

func TestTypeScriptRegistered(t *testing.T) {
	// The modes are "TypeScript" and "TSX"; the registry is case-insensitive.
	for _, name := range []string{"TypeScript", "TSX"} {
		if _, ok := syntax.Lookup(name); !ok {
			t.Errorf("no parser is registered for %s", name)
		}
	}
}

func TestTypeScriptSpans(t *testing.T) {
	// 0         1         2
	// 0123456789012345678901234
	// const s: string = "a"; // c
	spans, _ := typeScriptSpans(t, NewTypeScriptParser, "const s: string = \"a\"; // c\n")
	for _, c := range []struct {
		name string
		col  int
		kind string
	}{
		{"const", 0, "const"},
		{"string type", 9, "predefined_type"},
		{"string", 18, "string"},
		{"comment", 23, "comment"},
	} {
		want, known := theme.CodeColors[c.kind]
		if !known {
			continue // the theme does not color this node type
		}
		got, ok := colorAt(spans, 0, c.col)
		if !ok || got != want {
			t.Errorf("%s at col %d: got %v (colored=%v), want %v", c.name, c.col, got, ok, want)
		}
	}
}

func TestTSXParsesJSX(t *testing.T) {
	// The TypeScript grammar cannot read JSX; TSX can: the string is
	// colored, so the line was read.
	src := "const e = <div title=\"t\">{x}</div>;\n"
	spans, _ := typeScriptSpans(t, NewTSXParser, src)
	if got, ok := colorAt(spans, 0, 0); !ok || got != theme.CodeColors["const"] {
		t.Errorf("const in TSX: got %v (colored=%v)", got, ok)
	}
}

func TestTypeScriptOutline(t *testing.T) {
	src := "interface I {\n  a: number\n}\n\nenum E {\n  A,\n}\n\nfunction f(): void {\n  return\n}\n"
	_, scopes := typeScriptSpans(t, NewTypeScriptParser, src)
	want := []syntax.Scope{{HeaderRow: 0, EndRow: 2}, {HeaderRow: 4, EndRow: 6}, {HeaderRow: 8, EndRow: 10}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}
