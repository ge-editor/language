//go:build cts

package treesitter

import (
	"testing"

	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func TestCSSRegistered(t *testing.T) {
	// The modes are "CSS" and "SCSS"; the registry is case-insensitive.
	for _, name := range []string{"CSS", "SCSS"} {
		if _, ok := syntax.Lookup(name); !ok {
			t.Errorf("no parser is registered for %s", name)
		}
	}
}

func TestCSSSpans(t *testing.T) {
	// 0         1         2         3         4
	// 0123456789012345678901234567890123456789012345
	// a.b#c { color: #fff !important; margin: 1px; }
	// /* c */
	// @media screen and (max-width: 1px) { .x { y: url(a); } }
	src := "a.b#c { color: #fff !important; margin: 1px; }\n/* c */\n" +
		"@media screen and (max-width: 1px) { .x { y: url(a); } }\n"
	spans, scopes := typeScriptSpans(t, NewCSSParser, src)
	for _, c := range []struct {
		name     string
		row, col int
		key      string
	}{
		{"tag", 0, 0, "css.tag_name"},
		{".", 0, 1, "css.."},
		{"class", 0, 2, "css.class_name"},
		{"#", 0, 3, "css.#"},
		{"id", 0, 4, "css.id_name"},
		{"property", 0, 8, "css.property_name"},
		{"# of the color", 0, 15, "css.color_value"},
		{"color", 0, 17, "css.color_value"},
		{"!important", 0, 20, "css.important"},
		{"number", 0, 40, "css.integer_value"},
		{"unit", 0, 42, "css.integer_value"},
		{"comment", 1, 3, "css.comment"},
		{"@media", 2, 0, "css.@media"},
		{"screen", 2, 7, "css.keyword_query"},
		{"and", 2, 14, "css.and"},
		{"feature", 2, 19, "css.feature_name"},
		{"function", 2, 45, "css.function_name"},
		{"url value", 2, 49, "css.plain_value"},
	} {
		want, known := theme.CodeColors[c.key]
		if !known {
			t.Errorf("%s: theme has no %s", c.name, c.key)
			continue
		}
		got, ok := colorAt(spans, c.row, c.col)
		if !ok || got != want {
			t.Errorf("%s at %d:%d: got %v (colored=%v), want %v", c.name, c.row, c.col, got, ok, want)
		}
	}
	if _, ok := colorAt(spans, 0, 13); ok { // the : of the declaration
		t.Error("the colon is colored")
	}

	// The rule set of row 0, and @media (whose rule set is on its row).
	want := []syntax.Scope{{HeaderRow: 0, EndRow: 0}, {HeaderRow: 2, EndRow: 2}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}

func TestCSSAtRuleScopeNeedsBlock(t *testing.T) {
	src := "@layer a, b;\n@font-face {\n  font-family: \"A\";\n}\n"
	_, scopes := typeScriptSpans(t, NewCSSParser, src)
	want := []syntax.Scope{{HeaderRow: 1, EndRow: 3}}
	if len(scopes) != 1 || scopes[0] != want[0] {
		t.Errorf("scopes = %v, want %v", scopes, want)
	}
}

func TestSCSSSpans(t *testing.T) {
	src := "$a: 1px;\n// c\n@mixin m($x) {\n  w: $x;\n}\n.p {\n  @include m(2px);\n  &:hover { c: d; }\n}\n"
	spans, scopes := typeScriptSpans(t, NewSCSSParser, src)
	for _, c := range []struct {
		name     string
		row, col int
		key      string
	}{
		{"$a:", 0, 0, "css.variable"},
		{"// comment", 1, 0, "css.js_comment"},
		{"@mixin", 2, 0, "css.@mixin"},
		{"mixin name", 2, 7, "css.mixin_name"},
		{"parameter", 2, 9, "css.variable"},
		{"property", 3, 2, "css.property_name"},
		{"variable", 3, 5, "css.variable"},
		{"@include", 6, 2, "css.@include"},
		{"included name", 6, 11, "css.mixin_name"},
		{"&", 7, 2, "css.nesting_selector"},
	} {
		want, known := theme.CodeColors[c.key]
		if !known {
			t.Errorf("%s: theme has no %s", c.name, c.key)
			continue
		}
		got, ok := colorAt(spans, c.row, c.col)
		if !ok || got != want {
			t.Errorf("%s at %d:%d: got %v (colored=%v), want %v", c.name, c.row, c.col, got, ok, want)
		}
	}

	want := []syntax.Scope{{HeaderRow: 2, EndRow: 4}, {HeaderRow: 5, EndRow: 8}, {HeaderRow: 7, EndRow: 7}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}

func TestIsCSSType(t *testing.T) {
	for typ, want := range map[string]bool{
		"":                        true,
		"text/css":                true,
		"TEXT/CSS; charset=utf-8": true,
		"text/x-scss":             false,
		"text/less":               false,
	} {
		if got := isCSSType(typ); got != want {
			t.Errorf("isCSSType(%q) = %v, want %v", typ, got, want)
		}
	}
}
