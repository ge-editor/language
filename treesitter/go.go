//go:build cts

// Package treesitter implements editorleaf/syntax.Parser for Go, using
// the official C tree-sitter runtime through cgo
// (github.com/tree-sitter/go-tree-sitter) and the Go grammar
// (github.com/tree-sitter/tree-sitter-go).
//
// This file only builds with `-tags cts`, and only this package (plus its
// two direct dependencies above) requires cgo / a C compiler. Nothing
// else in ge does. See ge/register_treesitter.go for how it gets linked
// into the default-off, opt-in build.
//
// # API surface confirmed / still unverified against your installed version
//
// Confirmed against pkg.go.dev for github.com/tree-sitter/go-tree-sitter
// v0.25.0 (the version in language/go.sum as of this writing):
//
//   - Parser.ParseWithOptions(callback func(int, Point) []byte,
//     oldTree *Tree, options *ParseOptions) *Tree -- note it takes a
//     read callback, not src directly, and options is a pointer.
//     Parser.Parse(text, oldTree) is the plain byte-slice method but has
//     no cancellation hook; ParseCtx is deprecated in favor of
//     ParseWithOptions.
//   - ParseOptions.ProgressCallback is func(ParseState) bool (value,
//     not *ParseState).
//
// Not directly confirmed (best-effort from docs; a compile error here is
// the same quick fix as above):
//
//   - ts.Tree.Edit takes *ts.InputEdit (a pointer) -- confirm value vs
//     pointer.
//   - Node.Kind() -- some versions name this Type() instead
//     (Kind is the current upstream name as of this writing).
//   - TreeCursor field/method names for the manual walk below
//     (GotoFirstChild / GotoNextSibling / GotoParent). These mirror the
//     C API closely and are very unlikely to differ, but were not
//     directly confirmed here.
//
// Run `go build -tags cts ./...`; every mismatch above is a compile
// error, not a silent bug.
package treesitter

import (
	"context"

	ts "github.com/tree-sitter/go-tree-sitter"
	tsgo "github.com/tree-sitter/tree-sitter-go/bindings/go"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	syntax.Register("go", NewGoParser)
}

// NewGoParser is a syntax.Factory for Go.
func NewGoParser() syntax.Parser {
	g := &goParser{}
	g.init(ts.NewLanguage(tsgo.Language()), "go", goScopes, g.buildSpans)
	return g
}

// goParser colors Go by the kinds of the nodes (buildSpans); the rest is
// tsParser.
type goParser struct{ tsParser }

// goScopes are the Go nodes whose first row Sticky Scroll keeps on screen.
// Function literals and the members of a struct or interface are left out.
var goScopes = kindIn("function_declaration", "method_declaration", "type_spec")

// buildSpans walks the whole tree and maps each named node's Kind() to a
// color via theme.CodeColors, then resolves the result into the sorted,
// non-overlapping form editorleaf/syntax.Parser promises its caller.
//
// This mirrors the approach in documents/treesitter.md (color by grammar
// node type) rather than a tree-sitter highlights query, since
// theme.CodeColors is already keyed by node type
// (e.g. "interpreted_string_literal", "comment", "identifier").
//
// Walking the whole tree on every keystroke is the simplest correct
// thing and is what this skeleton does; if it shows up in profiles on
// large files, restrict the walk to the currently visible row range
// first (ts.TreeCursor supports seeking to a byte/point range in recent
// versions) before optimizing further.
func (g *goParser) buildSpans(ctx context.Context, _ []byte) []highlight.Span {
	if g.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := g.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		// In tree-sitter, keywords such as package and func are not named nodes
		// but anonymous nodes that come from literal strings in the grammar.
		// They are all skipped by an implementation that:
		// - walks only nodes for which node.IsNamed() is true
		// - traverses with NamedChild / NamedChildCount
		// - decides from the output of ToSexp() (S-expressions omit anonymous nodes)
		// So do not filter by IsNamed().
		style, ok := theme.CodeColors[n.Kind()]
		if !ok {
			return
		}
		sp, ep := n.StartPosition(), n.EndPosition()
		raw = append(raw, highlight.Span{
			Start: editbuffer.RowsPos{RowIndex: int(sp.Row), ColIndex: int(sp.Column)},
			End:   editbuffer.RowsPos{RowIndex: int(ep.Row), ColIndex: int(ep.Column)},
			Color: style,
			// Without this, editorleaf.go's drawEditorleaf renders a
			// span using the zero-value tcell.Style (no color) whenever
			// the cursor sits inside it (see FindHighlightSpan's
			// isOnCursor / span.ColorIfActive branch) -- i.e. whatever
			// token you're actively editing would always look
			// unhighlighted. Use the same color so editing a token
			// doesn't visually "turn off" its highlighting.
			ColorIfActive: style,
		})
	})
	if ctx.Err() != nil {
		return nil
	}

	return flattenSpans(raw)
}
