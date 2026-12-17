//go:build cts

// go get github.com/tree-sitter/tree-sitter-css@v0.25.0
// (SCSS: the grammar is vendored in ./scss, see there.)

// This file implements editorleaf/syntax.Parser for CSS (.css) and SCSS
// (.scss), with the official C tree-sitter runtime through cgo, the grammar
// of github.com/tree-sitter/tree-sitter-css and the one of
// github.com/tree-sitter-grammars/tree-sitter-scss (which extends the grammar
// of CSS). It follows c.go: one tree, walked once, colored by node type, and
// builds only with `-tags cts`.
//
// The colors are looked up as "css."+kind in theme.CodeColors, as C does
// with "c.": the grammar names its tokens "and", "from", "if", "@import" ...,
// and the plain names would color them in the other languages (and theirs
// here). The SCSS grammar uses the same keys as CSS.
//
// Two node kinds are colored by what they are rather than by their kind:
//
//   - property_name: a property whose name starts with $ is the assignment
//     of a SCSS variable ($primary: #333;), colored as a variable
//     ("css.variable").
//   - identifier: the name of a SCSS mixin or function, where it is defined
//     (@mixin, @function) or used (@include), is colored as a function
//     ("css.mixin_name"). The other identifiers are inside a node that is
//     colored already (a class name ...).
//
// What the SCSS grammar cannot read (v1.0.0): !default and !global, the maps
// ($m: (a: 1)), @use ... as, @extend of a %placeholder, @at-root followed by
// a selector, @import of several files and @each over a list written out.
// They become ERROR nodes: the tokens inside them are still colored by kind,
// but the structure around them can be lost (a rule set may not fold).
//
// Sticky Scroll keeps the first row of the rule sets and of the at-rules
// that have a block (@media, @supports, @keyframes ..., and @mixin and
// @function in SCSS) on screen, and they fold (syntax.FoldsFromOutline).
package treesitter

import (
	"context"

	"github.com/gdamore/tcell/v3"
	ts "github.com/tree-sitter/go-tree-sitter"
	tscss "github.com/tree-sitter/tree-sitter-css/bindings/go"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/language/treesitter/scss"
	"github.com/ge-editor/theme"
)

func init() {
	// The names of language/mode.NewCSSMode and NewSCSSMode.
	syntax.Register("css", NewCSSParser)
	syntax.Register("scss", NewSCSSParser)
}

// NewCSSParser is a syntax.Factory for CSS.
func NewCSSParser() syntax.Parser {
	return newCSSFamilyParser(ts.NewLanguage(tscss.Language()), "css", cssScopes)
}

// NewSCSSParser is a syntax.Factory for SCSS.
func NewSCSSParser() syntax.Parser {
	return newCSSFamilyParser(ts.NewLanguage(scss.Language()), "scss", scssScopes)
}

func newCSSFamilyParser(lang *ts.Language, name string, scopes func(*ts.Node) bool) *cssParser {
	c := &cssParser{}
	c.init(lang, name, scopes, c.buildSpans)
	return c
}

// cssParser colors CSS and SCSS by the kinds of the nodes (buildSpans); the
// rest is tsParser.
type cssParser struct{ tsParser }

// withBlock accepts the nodes of kinds that have a block: an at-rule is a
// scope where it has one (@font-face { ... }), not where it ends with a
// semicolon (@layer a, b;). The grammars give the block no field name.
func withBlock(kinds ...string) func(*ts.Node) bool {
	is := kindIn(kinds...)
	return func(n *ts.Node) bool {
		if !is(n) {
			return false
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			if c := n.NamedChild(i); c != nil && c.Kind() == "block" {
				return true
			}
		}
		return false
	}
}

// cssScopes are the CSS nodes whose first row Sticky Scroll keeps on screen:
// the rule sets (nested ones too) and the at-rules with a block.
var cssScopes = anyOf(
	kindIn("rule_set", "media_statement", "supports_statement",
		"keyframes_statement", "scope_statement"),
	withBlock("at_rule"),
)

// scssScopes are those of CSS, and the mixins and functions of SCSS. The
// @if, @each, @for and @while blocks are left out, like the if and for of
// the other languages.
var scssScopes = anyOf(
	cssScopes,
	kindIn("mixin_statement", "function_statement", "at_root_statement"),
)

// cssColor is the color of a CSS or SCSS node kind ("css."+kind in
// theme.CodeColors).
func cssColor(kind string) (tcell.Style, bool) {
	s, ok := theme.CodeColors["css."+kind]
	return s, ok
}

// cssColorKey is the key of n in theme.CodeColors without "css.": its kind,
// or what it is for the two kinds the file comment tells; "" when it is not
// colored.
func cssColorKey(n *ts.Node, src []byte) string {
	kind := n.Kind()
	switch kind {
	case "property_name":
		if start := n.StartByte(); start < uint(len(src)) && src[start] == '$' {
			return "variable" // $name: value; (SCSS)
		}
	case "#", ".":
		// The # of an id and the . of a class; the # of a color value is
		// colored with the value.
		if p := n.Parent(); p == nil || (p.Kind() != "id_selector" && p.Kind() != "class_selector") {
			return ""
		}
	case "identifier":
		if p := n.Parent(); p != nil {
			switch p.Kind() {
			case "mixin_statement", "function_statement", "include_statement":
				return "mixin_name"
			}
		}
	}
	return kind
}

// buildSpans walks the whole tree and maps each node to a color (see
// cssColorKey), and then resolves the result into the sorted,
// non-overlapping form syntax.Parser promises.
func (c *cssParser) buildSpans(ctx context.Context, src []byte) []highlight.Span {
	if c.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := c.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		style, ok := cssColor(cssColorKey(n, src))
		if !ok {
			return
		}
		raw = append(raw, nodeSpan(n, style))
	})
	if ctx.Err() != nil {
		return nil
	}

	return flattenSpans(raw)
}
