//go:build cts

// go get github.com/tree-sitter/tree-sitter-javascript@v0.25.0

// This file implements editorleaf/syntax.Parser for JavaScript (.js, .mjs,
// .cjs and .jsx: the grammar includes JSX), with the official C tree-sitter
// runtime through cgo and the grammar of
// github.com/tree-sitter/tree-sitter-javascript. It follows go.go: the same
// single-tree traversal, colored by node type with theme.CodeColors, and
// builds only with `-tags cts`.
//
// What differs from the Go parser is the template literal. A template string
// has code inside it (`a ${b} c`), so coloring the whole node as a string
// would paint the code of ${...} as a string too (flattenSpans only keeps the
// colored nodes inside it, like a keyword, not the identifiers between).
// Its parts outside the substitutions are colored one by one instead; see
// templateStringSpans.
package treesitter

import (
	"context"

	ts "github.com/tree-sitter/go-tree-sitter"
	tsjs "github.com/tree-sitter/tree-sitter-javascript/bindings/go"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	// The name of language/mode.JavaScriptMode.
	syntax.Register("javascript", NewJavaScriptParser)
}

// NewJavaScriptParser is a syntax.Factory for JavaScript.
func NewJavaScriptParser() syntax.Parser {
	return newJavaScriptFamilyParser(ts.NewLanguage(tsjs.Language()), "javascript", javaScriptScopes)
}

// newJavaScriptFamilyParser is the parser of JavaScript and of the languages
// whose grammar extends it (TypeScript, TSX: see typescript.go): the same
// walk and coloring with another grammar. name labels a failure; scopes are
// the nodes of Sticky Scroll.
func newJavaScriptFamilyParser(lang *ts.Language, name string, scopes func(*ts.Node) bool) *javaScriptParser {
	j := &javaScriptParser{}
	j.init(lang, name, scopes, j.buildSpans)
	return j
}

// javaScriptParser colors JavaScript, TypeScript and TSX by the kinds of
// the nodes (buildSpans); the rest is tsParser.
type javaScriptParser struct{ tsParser }

// javaScriptScopes are the JavaScript nodes whose first row Sticky Scroll
// keeps on screen: functions, classes and methods. Arrow functions and
// function expressions are left out, like the function literals of Go.
var javaScriptScopes = kindIn(
	"function_declaration",
	"generator_function_declaration",
	"class_declaration",
	"method_definition",
)

// templateStringSpans returns the spans of a template string: its parts
// outside the ${...} substitutions, each run of them as one span. The code
// inside a substitution is colored by the walk, like any other code.
func templateStringSpans(n *ts.Node) []highlight.Span {
	style := theme.CodeColors["string"]

	var out []highlight.Span
	var start, end *ts.Point // the run being collected

	flush := func() {
		if start == nil {
			return
		}
		out = append(out, highlight.Span{
			Start:         editbuffer.RowsPos{RowIndex: int(start.Row), ColIndex: int(start.Column)},
			End:           editbuffer.RowsPos{RowIndex: int(end.Row), ColIndex: int(end.Column)},
			Color:         style,
			ColorIfActive: style,
		})
		start, end = nil, nil
	}

	for i := uint(0); i < n.ChildCount(); i++ {
		c := n.Child(i)
		if c == nil {
			continue
		}
		if c.Kind() == "template_substitution" {
			flush()
			continue
		}
		sp, ep := c.StartPosition(), c.EndPosition()
		if start == nil {
			start = &sp
		}
		end = &ep
	}
	flush()
	return out
}

// buildSpans walks the whole tree and maps each node's Kind() to a color via
// theme.CodeColors (see goParser.buildSpans), and then resolves the result
// into the sorted, non-overlapping form syntax.Parser promises.
func (j *javaScriptParser) buildSpans(ctx context.Context, _ []byte) []highlight.Span {
	if j.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := j.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		if n.Kind() == "template_string" {
			raw = append(raw, templateStringSpans(n)...)
			return
		}
		style, ok := theme.CodeColors[n.Kind()]
		if !ok {
			return
		}
		sp, ep := n.StartPosition(), n.EndPosition()
		raw = append(raw, highlight.Span{
			Start: editbuffer.RowsPos{RowIndex: int(sp.Row), ColIndex: int(sp.Column)},
			End:   editbuffer.RowsPos{RowIndex: int(ep.Row), ColIndex: int(ep.Column)},
			Color: style,
			// The same color under the cursor, so that the token being
			// edited does not look unhighlighted (see goParser.buildSpans).
			ColorIfActive: style,
		})
	})
	if ctx.Err() != nil {
		return nil
	}

	return flattenSpans(raw)
}
