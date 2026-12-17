//go:build cts

// go get github.com/tree-sitter-grammars/tree-sitter-markdown@v0.5.1

// Package treesitter implements editorleaf/syntax.Parser for Markdown,
// using the official C tree-sitter runtime through cgo.
//
// The Markdown grammar is provided by
// github.com/tree-sitter-grammars/tree-sitter-markdown.
//
// This file only builds with `-tags cts`, matching the other Tree-sitter
// parsers in this package.
package treesitter

import (
	"context"

	// tsmd "github.com/tree-sitter-grammars/tree-sitter-markdown/bindings/go"
	tsmd "github.com/Bitspark/tree-sitter-markdown/bindings/go"
	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	syntax.Register("markdown", NewMarkdownParser)
}

// NewMarkdownParser is a syntax.Factory for Markdown.
//
// The Markdown grammar is a block grammar. Inline Markdown is represented
// by inline nodes in the block tree, so this parser intentionally follows
// the same single-tree traversal model as the Go parser.
func NewMarkdownParser() syntax.Parser {
	m := &markdownParser{}
	m.init(ts.NewLanguage(tsmd.Language()), "markdown", markdownScope, m.buildSpans)
	return m
}

// markdownParser colors Markdown by the kinds of the nodes (buildSpans);
// the rest is tsParser.
type markdownParser struct{ tsParser }

// markdownScope accepts a section that starts with a heading. A section is
// the heading and everything up to the next heading of the same or a higher
// level, so the sections around the cursor are its chain of headings.
// (Unverified against the Bitspark grammar: if it has no "section" node the
// outline is empty and Sticky Scroll does nothing for Markdown.)
func markdownScope(n *ts.Node) bool {
	if n.Kind() != "section" {
		return false
	}
	first := n.NamedChild(0)
	if first == nil {
		return false
	}
	k := first.Kind()
	return k == "atx_heading" || k == "setext_heading"
}

// buildSpans walks the Markdown syntax tree and maps node kinds to
// theme.CodeColors. Only node kinds already present in the theme are emitted.
//
// This deliberately does not introduce a Markdown-specific color vocabulary.
// It lets the existing theme decide which Markdown node types should be
// visible, while preserving the same syntax.Parser contract as the Go parser.
func (m *markdownParser) buildSpans(ctx context.Context, _ []byte) []highlight.Span {
	if m.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := m.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		if !n.IsNamed() {
			return
		}

		style, ok := theme.CodeColors[n.Kind()]
		if !ok {
			return
		}

		sp, ep := n.StartPosition(), n.EndPosition()
		raw = append(raw, highlight.Span{
			Start: editbuffer.RowsPos{
				RowIndex: int(sp.Row),
				ColIndex: int(sp.Column),
			},
			End: editbuffer.RowsPos{
				RowIndex: int(ep.Row),
				ColIndex: int(ep.Column),
			},
			Color:         style,
			ColorIfActive: style,
		})
	})

	if ctx.Err() != nil {
		return nil
	}

	return flattenSpans(raw)
}
