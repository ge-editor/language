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
	p := ts.NewParser()
	if err := p.SetLanguage(lang); err != nil {
		// See NewGoParser: only a packaging mistake can make this fail.
		panic("treesitter: SetLanguage(" + name + ") failed: " + err.Error())
	}
	return &javaScriptParser{lang: lang, name: name, scopes: scopes, parser: p}
}

type javaScriptParser struct {
	lang   *ts.Language
	name   string              // of the grammar, for messages
	scopes func(*ts.Node) bool // the nodes of Sticky Scroll
	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline
}

// javaScriptScopes are the JavaScript nodes whose first row Sticky Scroll
// keeps on screen: functions, classes and methods. Arrow functions and
// function expressions are left out, like the function literals of Go.
var javaScriptScopes = kindIn(
	"function_declaration",
	"generator_function_declaration",
	"class_declaration",
	"method_definition",
)

// Outline implements syntax.OutlineProvider.
func (j *javaScriptParser) Outline() []syntax.Scope { return j.outline }

func (j *javaScriptParser) updateOutline(ctx context.Context) {
	if o := buildOutline(ctx, j.tree, j.scopes); ctx.Err() == nil {
		j.outline = o
	}
}

func (j *javaScriptParser) Parse(ctx context.Context, src []byte) {
	j.replaceTree(j.parseWithCancel(ctx, src, nil))
	if ctx.Err() != nil {
		return
	}
	spans := j.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	j.spans = spans
	j.updateOutline(ctx)
}

func (j *javaScriptParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
	if j.tree == nil {
		j.Parse(ctx, src)
		return
	}

	j.tree.Edit(&ts.InputEdit{
		StartByte:      uint(e.StartByte),
		OldEndByte:     uint(e.OldEndByte),
		NewEndByte:     uint(e.NewEndByte),
		StartPosition:  ts.Point{Row: uint(e.StartRow), Column: uint(e.StartCol)},
		OldEndPosition: ts.Point{Row: uint(e.OldEndRow), Column: uint(e.OldEndCol)},
		NewEndPosition: ts.Point{Row: uint(e.NewEndRow), Column: uint(e.NewEndCol)},
	})

	j.replaceTree(j.parseWithCancel(ctx, src, j.tree))
	if ctx.Err() != nil {
		return
	}
	spans := j.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	j.spans = spans
	j.updateOutline(ctx)
}

func (j *javaScriptParser) Spans() []highlight.Span { return j.spans }

func (j *javaScriptParser) Close() {
	j.replaceTree(nil)
}

// replaceTree installs next as j.tree, closing whatever was there before
// (see goParser.replaceTree).
func (j *javaScriptParser) replaceTree(next *ts.Tree) {
	if j.tree != nil && j.tree != next {
		j.tree.Close()
	}
	j.tree = next
}

// parseWithCancel parses src, aborting early if ctx is done before the parse
// finishes (see goParser.parseWithCancel).
func (j *javaScriptParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
	read := func(offset int, _ ts.Point) []byte {
		if offset < 0 || offset >= len(src) {
			return nil
		}
		return src[offset:]
	}

	t := j.parser.ParseWithOptions(read, old, &ts.ParseOptions{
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
		// Cancelled (or failed): replace the parser, as the Go parser does
		// (see recoverAfterCancel), and keep the tree we have.
		j.parser = recoverAfterCancel(j.parser, j.lang, j.name)
		return old
	}
	return t
}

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
func (j *javaScriptParser) buildSpans(ctx context.Context) []highlight.Span {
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
