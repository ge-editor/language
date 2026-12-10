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
	p := ts.NewParser()
	if err := p.SetLanguage(lang); err != nil {
		// See NewGoParser: only a packaging mistake can make this fail.
		panic("treesitter: SetLanguage(" + name + ") failed: " + err.Error())
	}
	return &cssParser{lang: lang, name: name, scopes: scopes, parser: p}
}

type cssParser struct {
	lang   *ts.Language
	name   string              // of the grammar, for messages
	scopes func(*ts.Node) bool // the nodes of Sticky Scroll
	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline
}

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

// Outline implements syntax.OutlineProvider.
func (c *cssParser) Outline() []syntax.Scope { return c.outline }

func (c *cssParser) updateOutline(ctx context.Context) {
	if o := buildOutline(ctx, c.tree, c.scopes); ctx.Err() == nil {
		c.outline = o
	}
}

func (c *cssParser) Parse(ctx context.Context, src []byte) {
	c.replaceTree(c.parseWithCancel(ctx, src, nil))
	if ctx.Err() != nil {
		return
	}
	spans := c.buildSpans(ctx, src)
	if ctx.Err() != nil {
		return
	}
	c.spans = spans
	c.updateOutline(ctx)
}

func (c *cssParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
	if c.tree == nil {
		c.Parse(ctx, src)
		return
	}

	c.tree.Edit(&ts.InputEdit{
		StartByte:      uint(e.StartByte),
		OldEndByte:     uint(e.OldEndByte),
		NewEndByte:     uint(e.NewEndByte),
		StartPosition:  ts.Point{Row: uint(e.StartRow), Column: uint(e.StartCol)},
		OldEndPosition: ts.Point{Row: uint(e.OldEndRow), Column: uint(e.OldEndCol)},
		NewEndPosition: ts.Point{Row: uint(e.NewEndRow), Column: uint(e.NewEndCol)},
	})

	c.replaceTree(c.parseWithCancel(ctx, src, c.tree))
	if ctx.Err() != nil {
		return
	}
	spans := c.buildSpans(ctx, src)
	if ctx.Err() != nil {
		return
	}
	c.spans = spans
	c.updateOutline(ctx)
}

func (c *cssParser) Spans() []highlight.Span { return c.spans }

func (c *cssParser) Close() {
	c.replaceTree(nil)
}

// replaceTree installs next as c.tree, closing whatever was there before
// (see goParser.replaceTree).
func (c *cssParser) replaceTree(next *ts.Tree) {
	if c.tree != nil && c.tree != next {
		c.tree.Close()
	}
	c.tree = next
}

// parseWithCancel parses src, aborting early if ctx is done before the parse
// finishes (see goParser.parseWithCancel). A minified style sheet is one
// long row: it is cancelled and parsed again like any other file.
func (c *cssParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
	read := func(offset int, _ ts.Point) []byte {
		if offset < 0 || offset >= len(src) {
			return nil
		}
		return src[offset:]
	}

	t := c.parser.ParseWithOptions(read, old, &ts.ParseOptions{
		ProgressCallback: func(_ ts.ParseState) bool {
			select {
			case <-ctx.Done():
				return true // ask tree-sitter to stop
			default:
				return false
			}
		},
	})
	if t == nil {
		// Cancelled (or failed): replace the parser (see
		// recoverAfterCancel), and keep the tree we have.
		c.parser = recoverAfterCancel(c.parser, c.lang, c.name)
		return old
	}
	return t
}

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
