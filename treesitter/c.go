//go:build cts

// go get github.com/tree-sitter/tree-sitter-c@v0.23.4
// go get github.com/tree-sitter/tree-sitter-cpp@v0.23.4

// This file implements editorleaf/syntax.Parser for C (.c, and the .h of a C
// project) and C++ (.cc, .cpp, .hpp, ...: see language/mode/c.go), with the
// official C tree-sitter runtime through cgo and the grammars of
// github.com/tree-sitter/tree-sitter-c and tree-sitter-cpp (which extends
// the grammar of C). It follows javascript.go: one tree, walked once,
// colored by node type, and builds only with `-tags cts`.
//
// The colors are looked up as "c."+kind in theme.CodeColors, as HTML does
// with "html.": the keywords of C and C++ that other languages have too
// (enum, class, namespace ...) are not colored there, and the plain names
// would color them. The C++ grammar uses the same keys as C.
//
// What is colored: the comments, the string and character literals (and the
// <file> of #include), the keywords and the types that are keywords (int,
// unsigned long, auto ...), the directives of the preprocessor and the
// literals true, false, NULL, nullptr and this. The body of a #define is
// text to the grammar and stays uncolored.
package treesitter

import (
	"context"

	"github.com/gdamore/tcell/v3"
	ts "github.com/tree-sitter/go-tree-sitter"
	tsc "github.com/tree-sitter/tree-sitter-c/bindings/go"
	tscpp "github.com/tree-sitter/tree-sitter-cpp/bindings/go"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	// The names of language/mode.NewCMode and NewCppMode.
	syntax.Register("c", NewCParser)
	syntax.Register("c++", NewCppParser)
}

// NewCParser is a syntax.Factory for C.
func NewCParser() syntax.Parser {
	return newCFamilyParser(ts.NewLanguage(tsc.Language()), "c", cScopes)
}

// NewCppParser is a syntax.Factory for C++.
func NewCppParser() syntax.Parser {
	return newCFamilyParser(ts.NewLanguage(tscpp.Language()), "cpp", cppScopes)
}

func newCFamilyParser(lang *ts.Language, name string, scopes func(*ts.Node) bool) *cParser {
	p := ts.NewParser()
	if err := p.SetLanguage(lang); err != nil {
		// See NewGoParser: only a packaging mistake can make this fail.
		panic("treesitter: SetLanguage(" + name + ") failed: " + err.Error())
	}
	return &cParser{lang: lang, name: name, scopes: scopes, parser: p}
}

type cParser struct {
	lang   *ts.Language
	name   string              // of the grammar, for messages
	scopes func(*ts.Node) bool // the nodes of Sticky Scroll
	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline
}

// withBody accepts the nodes of kinds that have a body: a struct, union,
// enum or class is a scope where it is defined (struct s { ... }), not where
// it is only named (struct s *p).
func withBody(kinds ...string) func(*ts.Node) bool {
	is := kindIn(kinds...)
	return func(n *ts.Node) bool {
		return is(n) && n.ChildByFieldName("body") != nil
	}
}

// cScopes are the C nodes whose first row Sticky Scroll keeps on screen:
// the functions, and the structs, unions and enums that are defined.
var cScopes = anyOf(
	kindIn("function_definition"),
	withBody("struct_specifier", "union_specifier", "enum_specifier"),
)

// cppScopes are those of C, and the classes, namespaces and templates of
// C++. A method defined in its class is a function_definition too. A
// template keeps its template<...> row as well as the row of what it
// declares, when they are two.
var cppScopes = anyOf(
	kindIn("function_definition", "namespace_definition", "template_declaration"),
	withBody("struct_specifier", "union_specifier", "enum_specifier", "class_specifier"),
)

// anyOf accepts a node that one of fs accepts.
func anyOf(fs ...func(*ts.Node) bool) func(*ts.Node) bool {
	return func(n *ts.Node) bool {
		for _, f := range fs {
			if f(n) {
				return true
			}
		}
		return false
	}
}

// Outline implements syntax.OutlineProvider.
func (c *cParser) Outline() []syntax.Scope { return c.outline }

func (c *cParser) updateOutline(ctx context.Context) {
	if o := buildOutline(ctx, c.tree, c.scopes); ctx.Err() == nil {
		c.outline = o
	}
}

func (c *cParser) Parse(ctx context.Context, src []byte) {
	c.replaceTree(c.parseWithCancel(ctx, src, nil))
	if ctx.Err() != nil {
		return
	}
	spans := c.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	c.spans = spans
	c.updateOutline(ctx)
}

func (c *cParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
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
	spans := c.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	c.spans = spans
	c.updateOutline(ctx)
}

func (c *cParser) Spans() []highlight.Span { return c.spans }

func (c *cParser) Close() {
	c.replaceTree(nil)
}

// replaceTree installs next as c.tree, closing whatever was there before
// (see goParser.replaceTree).
func (c *cParser) replaceTree(next *ts.Tree) {
	if c.tree != nil && c.tree != next {
		c.tree.Close()
	}
	c.tree = next
}

// parseWithCancel parses src, aborting early if ctx is done before the parse
// finishes (see goParser.parseWithCancel).
func (c *cParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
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

// cColor is the color of a C or C++ node kind ("c."+kind in
// theme.CodeColors).
func cColor(kind string) (tcell.Style, bool) {
	s, ok := theme.CodeColors["c."+kind]
	return s, ok
}

// buildSpans walks the whole tree and maps each node's kind to a color (see
// cColor), and then resolves the result into the sorted, non-overlapping
// form syntax.Parser promises.
func (c *cParser) buildSpans(ctx context.Context) []highlight.Span {
	if c.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := c.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		style, ok := cColor(n.Kind())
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
