//go:build cts

// go get github.com/tree-sitter/tree-sitter-html@v0.23.2

// This file implements editorleaf/syntax.Parser for HTML (.html, .htm and
// .xhtml), with the official C tree-sitter runtime through cgo and the
// grammar of github.com/tree-sitter/tree-sitter-html. It follows
// javascript.go: one tree, walked once, colored by node type, and builds
// only with `-tags cts`.
//
// Two things differ from the other parsers:
//
//   - The colors are looked up as "html."+kind in theme.CodeColors. The
//     grammar names its punctuation "<", ">" and "=", which are operators in
//     Go and JavaScript: the plain names would color them there too.
//   - The code of a <script> element is colored as JavaScript, and the one
//     of a <style> element as CSS: the grammar leaves it as one raw_text
//     node, which is parsed again with the grammar of the language
//     (htmlParser.embeddedSpans).
//
// Sticky Scroll keeps the first row of the elements on screen, and the
// elements fold (syntax.FoldsFromOutline).
package treesitter

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v3"
	ts "github.com/tree-sitter/go-tree-sitter"
	tshtml "github.com/tree-sitter/tree-sitter-html/bindings/go"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	// The name of language/mode.HTMLMode.
	syntax.Register("html", NewHTMLParser)
}

// NewHTMLParser is a syntax.Factory for HTML.
func NewHTMLParser() syntax.Parser {
	lang := ts.NewLanguage(tshtml.Language())
	p := ts.NewParser()
	if err := p.SetLanguage(lang); err != nil {
		// See NewGoParser: only a packaging mistake can make this fail.
		panic("treesitter: SetLanguage(html) failed: " + err.Error())
	}
	return &htmlParser{lang: lang, parser: p}
}

type htmlParser struct {
	lang   *ts.Language
	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline

	// js parses the code of the <script> elements, css the one of the
	// <style> elements (each created on the first one). Each element is
	// parsed whole: they are small.
	js  syntax.Parser
	css syntax.Parser
}

// htmlScopes are the HTML nodes whose first row Sticky Scroll keeps on
// screen, and that fold.
var htmlScopes = kindIn("element", "script_element", "style_element")

// Outline implements syntax.OutlineProvider.
func (h *htmlParser) Outline() []syntax.Scope { return h.outline }

func (h *htmlParser) updateOutline(ctx context.Context) {
	if o := buildOutline(ctx, h.tree, htmlScopes); ctx.Err() == nil {
		h.outline = o
	}
}

func (h *htmlParser) Parse(ctx context.Context, src []byte) {
	h.replaceTree(h.parseWithCancel(ctx, src, nil))
	if ctx.Err() != nil {
		return
	}
	spans := h.buildSpans(ctx, src)
	if ctx.Err() != nil {
		return
	}
	h.spans = spans
	h.updateOutline(ctx)
}

func (h *htmlParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
	if h.tree == nil {
		h.Parse(ctx, src)
		return
	}

	h.tree.Edit(&ts.InputEdit{
		StartByte:      uint(e.StartByte),
		OldEndByte:     uint(e.OldEndByte),
		NewEndByte:     uint(e.NewEndByte),
		StartPosition:  ts.Point{Row: uint(e.StartRow), Column: uint(e.StartCol)},
		OldEndPosition: ts.Point{Row: uint(e.OldEndRow), Column: uint(e.OldEndCol)},
		NewEndPosition: ts.Point{Row: uint(e.NewEndRow), Column: uint(e.NewEndCol)},
	})

	h.replaceTree(h.parseWithCancel(ctx, src, h.tree))
	if ctx.Err() != nil {
		return
	}
	spans := h.buildSpans(ctx, src)
	if ctx.Err() != nil {
		return
	}
	h.spans = spans
	h.updateOutline(ctx)
}

func (h *htmlParser) Spans() []highlight.Span { return h.spans }

func (h *htmlParser) Close() {
	h.replaceTree(nil)
	for _, p := range []*syntax.Parser{&h.js, &h.css} {
		if *p != nil {
			(*p).Close()
			*p = nil
		}
	}
}

// replaceTree installs next as h.tree, closing whatever was there before
// (see goParser.replaceTree).
func (h *htmlParser) replaceTree(next *ts.Tree) {
	if h.tree != nil && h.tree != next {
		h.tree.Close()
	}
	h.tree = next
}

// parseWithCancel parses src, aborting early if ctx is done before the parse
// finishes (see goParser.parseWithCancel).
func (h *htmlParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
	read := func(offset int, _ ts.Point) []byte {
		if offset < 0 || offset >= len(src) {
			return nil
		}
		return src[offset:]
	}

	t := h.parser.ParseWithOptions(read, old, &ts.ParseOptions{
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
		h.parser = recoverAfterCancel(h.parser, h.lang, "html")
		return old
	}
	return t
}

// htmlColor is the color of an HTML node kind ("html."+kind in
// theme.CodeColors).
func htmlColor(kind string) (tcell.Style, bool) {
	s, ok := theme.CodeColors["html."+kind]
	return s, ok
}

// buildSpans walks the whole tree and maps each node's kind to a color (see
// htmlColor), colors the code of the scripts as JavaScript, and resolves the
// result into the sorted, non-overlapping form syntax.Parser promises.
func (h *htmlParser) buildSpans(ctx context.Context, src []byte) []highlight.Span {
	if h.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := h.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		switch n.Kind() {
		case "script_element":
			raw = append(raw, h.embeddedSpans(ctx, n, src, isJavaScriptType, &h.js, NewJavaScriptParser)...)
			return // its tags are colored as the walk goes into them
		case "style_element":
			raw = append(raw, h.embeddedSpans(ctx, n, src, isCSSType, &h.css, NewCSSParser)...)
			return
		}
		style, ok := htmlColor(n.Kind())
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

// nodeSpan is the span of n in style.
func nodeSpan(n *ts.Node, style tcell.Style) highlight.Span {
	sp, ep := n.StartPosition(), n.EndPosition()
	return highlight.Span{
		Start: editbuffer.RowsPos{RowIndex: int(sp.Row), ColIndex: int(sp.Column)},
		End:   editbuffer.RowsPos{RowIndex: int(ep.Row), ColIndex: int(ep.Column)},
		Color: style,
		// The same color under the cursor (see goParser.buildSpans).
		ColorIfActive: style,
	}
}

// embeddedSpans colors the code of a <script> or <style> element in its
// language: its raw_text is parsed with p (created by newParser on the first
// element), and the spans are moved to where the code is in the file. An
// element whose type attribute is not of the language (isType: a template,
// JSON ...) is left as it is.
func (h *htmlParser) embeddedSpans(ctx context.Context, element *ts.Node, src []byte,
	isType func(string) bool, p *syntax.Parser, newParser func() syntax.Parser,
) []highlight.Span {
	var code *ts.Node
	for i := uint(0); i < element.ChildCount(); i++ {
		c := element.Child(i)
		if c == nil {
			continue
		}
		switch c.Kind() {
		case "start_tag":
			if !isType(scriptType(c, src)) {
				return nil
			}
		case "raw_text":
			code = c
		}
	}
	if code == nil {
		return nil
	}
	start, end := code.StartByte(), code.EndByte()
	if start >= end || end > uint(len(src)) {
		return nil
	}

	if *p == nil {
		*p = newParser()
	}
	(*p).Parse(ctx, src[start:end])
	if ctx.Err() != nil {
		return nil
	}

	at := code.StartPosition()
	spans := (*p).Spans()
	out := make([]highlight.Span, 0, len(spans))
	for _, s := range spans {
		s.Start = shiftPos(s.Start, at)
		s.End = shiftPos(s.End, at)
		out = append(out, s)
	}
	return out
}

// shiftPos moves p, a position in code that starts at at, to the file: the
// first row of the code starts at the column of at.
func shiftPos(p editbuffer.RowsPos, at ts.Point) editbuffer.RowsPos {
	if p.RowIndex == 0 {
		p.ColIndex += int(at.Column)
	}
	p.RowIndex += int(at.Row)
	return p
}

// scriptType is the value of the type attribute of the start tag of a
// script or style, "" when there is none.
func scriptType(startTag *ts.Node, src []byte) string {
	for i := uint(0); i < startTag.ChildCount(); i++ {
		a := startTag.Child(i)
		if a == nil || a.Kind() != "attribute" {
			continue
		}
		var name, value string
		for j := uint(0); j < a.ChildCount(); j++ {
			c := a.Child(j)
			if c == nil {
				continue
			}
			switch c.Kind() {
			case "attribute_name":
				name = nodeText(c, src)
			case "attribute_value":
				value = nodeText(c, src)
			case "quoted_attribute_value":
				value = strings.Trim(nodeText(c, src), `"'`)
			}
		}
		if strings.EqualFold(name, "type") {
			return value
		}
	}
	return ""
}

// nodeText is the text of n in src.
func nodeText(n *ts.Node, src []byte) string {
	start, end := n.StartByte(), n.EndByte()
	if start > end || end > uint(len(src)) {
		return ""
	}
	return string(src[start:end])
}

// isCSSType reports whether the type of a style is CSS: none or text/css
// (the only one browsers apply).
func isCSSType(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t == "" || t == "text/css"
}

// isJavaScriptType reports whether the type of a script is JavaScript: none,
// "module", or a JavaScript MIME type.
func isJavaScriptType(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = strings.TrimSpace(t[:i]) // "text/javascript; charset=utf-8"
	}
	switch t {
	case "", "module", "text/javascript", "application/javascript",
		"text/ecmascript", "application/ecmascript", "text/jsx", "text/babel":
		return true
	}
	return false
}
