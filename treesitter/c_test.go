//go:build cts

package treesitter

import (
	"context"
	"testing"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func cSpans(t *testing.T, factory syntax.Factory, src string) ([]highlight.Span, []syntax.Scope) {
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

func TestCRegistered(t *testing.T) {
	// The modes are "C" and "C++"; the registry is case-insensitive.
	for _, name := range []string{"C", "C++"} {
		if _, ok := syntax.Lookup(name); !ok {
			t.Errorf("no parser is registered for %s", name)
		}
	}
}

type cColorCase struct {
	name     string
	row, col int
	key      string // in theme.CodeColors; "" means not colored
}

func checkCColors(t *testing.T, spans []highlight.Span, cases []cColorCase) {
	t.Helper()
	for _, c := range cases {
		got, ok := colorAt(spans, c.row, c.col)
		if c.key == "" {
			if ok {
				t.Errorf("%s at %d:%d is colored %v", c.name, c.row, c.col, got)
			}
			continue
		}
		want, known := theme.CodeColors[c.key]
		if !known {
			t.Errorf("theme has no %q", c.key)
			continue
		}
		if !ok || got != want {
			t.Errorf("%s at %d:%d: got %v (colored=%v), want %v", c.name, c.row, c.col, got, ok, want)
		}
	}
}

func TestCSpans(t *testing.T) {
	src := "#include <stdio.h>\n" + // 0
		"static unsigned int n = 0; // c\n" + // 1
		"int main(void) {\n" + // 2
		"\tif (n) return printf(\"%d\\n\", 'x');\n" + // 3
		"\treturn NULL == 0;\n" + // 4
		"}\n"
	spans, _ := cSpans(t, NewCParser, src)
	checkCColors(t, spans, []cColorCase{
		{"#include", 0, 0, "c.#include"},
		{"<stdio.h>", 0, 9, "c.system_lib_string"},
		{"static", 1, 0, "c.static"},
		{"unsigned", 1, 7, "c.unsigned"},
		{"int", 1, 16, "c.primitive_type"},
		{"n", 1, 20, ""},
		{"comment", 1, 28, "c.comment"},
		{"if", 3, 1, "c.if"},
		{"return", 3, 8, "c.return"},
		{"printf", 3, 15, ""},
		{"string", 3, 22, "c.string_literal"},
		{"char", 3, 30, "c.char_literal"},
		{"NULL", 4, 8, "c.null"},
	})
}

func TestCppSpans(t *testing.T) {
	src := "namespace ns {\n" + // 0
		"template <typename T> class A : public B {\n" + // 1
		"  auto f() { return this != nullptr; }\n" + // 2
		"};\n" + // 3
		"}\n"
	spans, _ := cSpans(t, NewCppParser, src)
	checkCColors(t, spans, []cColorCase{
		{"namespace", 0, 0, "c.namespace"},
		{"ns", 0, 10, ""},
		{"template", 1, 0, "c.template"},
		{"typename", 1, 10, "c.typename"},
		{"class", 1, 22, "c.class"},
		{"public", 1, 32, "c.public"},
		{"auto", 2, 2, "c.auto"},
		{"return", 2, 13, "c.return"},
		{"this", 2, 20, "c.this"},
	})
}

func TestCOutline(t *testing.T) {
	src := "struct s {\n" + // 0
		"  int a;\n" +
		"};\n" + // 2
		"struct s *p;\n" + // 3: only named, not a scope
		"int f(void)\n" + // 4
		"{\n" +
		"  return 0;\n" +
		"}\n" // 7
	_, scopes := cSpans(t, NewCParser, src)
	want := []syntax.Scope{{HeaderRow: 0, EndRow: 2}, {HeaderRow: 4, EndRow: 7}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}

func TestCppOutline(t *testing.T) {
	src := "namespace ns {\n" + // 0
		"class A {\n" + // 1
		"  void f() {\n" + // 2
		"  }\n" + // 3
		"};\n" + // 4
		"}\n" // 5
	_, scopes := cSpans(t, NewCppParser, src)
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
