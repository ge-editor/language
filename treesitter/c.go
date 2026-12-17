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
	c := &cParser{}
	c.init(lang, name, scopes, c.buildSpans)
	return c
}

// cParser colors C and C++ by the kinds of the nodes (buildSpans); the rest
// is tsParser.
type cParser struct{ tsParser }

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

// cColor is the color of a C or C++ node kind ("c."+kind in
// theme.CodeColors).
func cColor(kind string) (tcell.Style, bool) {
	s, ok := theme.CodeColors["c."+kind]
	return s, ok
}

// buildSpans walks the whole tree and maps each node's kind to a color (see
// cColor), and then resolves the result into the sorted, non-overlapping
// form syntax.Parser promises.
func (c *cParser) buildSpans(ctx context.Context, _ []byte) []highlight.Span {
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
