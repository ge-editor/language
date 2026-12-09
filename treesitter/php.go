//go:build cts

// go get github.com/tree-sitter/tree-sitter-php@v0.23.11

// This file implements editorleaf/syntax.Parser for PHP (.php, .phtml, ...),
// with the official C tree-sitter runtime through cgo and the grammar of
// github.com/tree-sitter/tree-sitter-php. It follows c.go: one tree, walked
// once, colored by node type ("php."+kind in theme.CodeColors, so that the
// keywords PHP shares with other languages are not colored there), and
// builds only with `-tags cts`.
//
// The grammar is the one of a whole PHP file (LanguagePHP): the text outside
// <?php ... ?> is read as text and stays uncolored (the HTML in it is not
// parsed as HTML).
//
// A double-quoted string and a heredoc have code inside them ("a $b c",
// "{$o->p}"), as the template literal of JavaScript has: coloring the whole
// node as a string would cut it at the first variable (flattenSpans keeps
// the colored nodes inside it, not the text after them). Their parts outside
// the interpolations are colored one by one instead; see stringPartSpans.
// The variables are colored (php.variable_name), inside the strings too.
package treesitter

import (
	"context"

	ts "github.com/tree-sitter/go-tree-sitter"
	tsphp "github.com/tree-sitter/tree-sitter-php/bindings/go"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/theme"
)

func init() {
	// The name of language/mode.PHPMode.
	syntax.Register("php", NewPHPParser)
}

// NewPHPParser is a syntax.Factory for PHP.
func NewPHPParser() syntax.Parser {
	lang := ts.NewLanguage(tsphp.LanguagePHP())
	p := ts.NewParser()
	if err := p.SetLanguage(lang); err != nil {
		// See NewGoParser: only a packaging mistake can make this fail.
		panic("treesitter: SetLanguage(php) failed: " + err.Error())
	}
	return &phpParser{lang: lang, parser: p}
}

type phpParser struct {
	lang   *ts.Language
	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline
}

// phpScopes are the PHP nodes whose first row Sticky Scroll keeps on screen:
// functions, classes and the like, their methods, and a namespace with a
// block (namespace X { ... }; not namespace X;). Closures and arrow
// functions are left out, like the function literals of Go.
var phpScopes = anyOf(
	kindIn(
		"function_definition",
		"method_declaration",
		"class_declaration",
		"interface_declaration",
		"trait_declaration",
		"enum_declaration",
	),
	withBody("namespace_definition"),
)

// Outline implements syntax.OutlineProvider.
func (p *phpParser) Outline() []syntax.Scope { return p.outline }

func (p *phpParser) updateOutline(ctx context.Context) {
	if o := buildOutline(ctx, p.tree, phpScopes); ctx.Err() == nil {
		p.outline = o
	}
}

func (p *phpParser) Parse(ctx context.Context, src []byte) {
	p.replaceTree(p.parseWithCancel(ctx, src, nil))
	if ctx.Err() != nil {
		return
	}
	spans := p.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	p.spans = spans
	p.updateOutline(ctx)
}

func (p *phpParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
	if p.tree == nil {
		p.Parse(ctx, src)
		return
	}

	p.tree.Edit(&ts.InputEdit{
		StartByte:      uint(e.StartByte),
		OldEndByte:     uint(e.OldEndByte),
		NewEndByte:     uint(e.NewEndByte),
		StartPosition:  ts.Point{Row: uint(e.StartRow), Column: uint(e.StartCol)},
		OldEndPosition: ts.Point{Row: uint(e.OldEndRow), Column: uint(e.OldEndCol)},
		NewEndPosition: ts.Point{Row: uint(e.NewEndRow), Column: uint(e.NewEndCol)},
	})

	p.replaceTree(p.parseWithCancel(ctx, src, p.tree))
	if ctx.Err() != nil {
		return
	}
	spans := p.buildSpans(ctx)
	if ctx.Err() != nil {
		return
	}
	p.spans = spans
	p.updateOutline(ctx)
}

func (p *phpParser) Spans() []highlight.Span { return p.spans }

func (p *phpParser) Close() {
	p.replaceTree(nil)
}

// replaceTree installs next as p.tree, closing whatever was there before
// (see goParser.replaceTree).
func (p *phpParser) replaceTree(next *ts.Tree) {
	if p.tree != nil && p.tree != next {
		p.tree.Close()
	}
	p.tree = next
}

// parseWithCancel parses src, aborting early if ctx is done before the parse
// finishes (see goParser.parseWithCancel).
func (p *phpParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
	read := func(offset int, _ ts.Point) []byte {
		if offset < 0 || offset >= len(src) {
			return nil
		}
		return src[offset:]
	}

	t := p.parser.ParseWithOptions(read, old, &ts.ParseOptions{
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
		p.parser = recoverAfterCancel(p.parser, p.lang, "php")
		return old
	}
	return t
}

// phpInterpolated are the strings that have code inside them: their parts
// are colored by stringPartSpans.
var phpInterpolated = map[string]bool{
	"encapsed_string": true, // "a $b"
	"heredoc":         true, // <<<EOT ... EOT
	"shell_command":   true, // `ls $dir`
}

// phpStringPart are the children of an interpolated string that are its
// text (the rest is code: variables, {...}). heredoc_body holds the parts
// and the code of a heredoc: it is looked into.
var phpStringPart = map[string]bool{
	`"`:               true,
	"`":               true,
	"string_content":  true,
	"string_value":    true,
	"escape_sequence": true,
	"<<<":             true,
	"heredoc_start":   true,
	"heredoc_end":     true,
}

// stringPartSpans returns the spans of the text of an interpolated string:
// its parts (phpStringPart) outside the code, each run of them as one span.
// The code inside is colored by the walk, like any other code.
func stringPartSpans(n *ts.Node) []highlight.Span {
	style := theme.CodeColors["php.string"]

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

	var visit func(n *ts.Node)
	visit = func(n *ts.Node) {
		for i := uint(0); i < n.ChildCount(); i++ {
			c := n.Child(i)
			if c == nil {
				continue
			}
			if c.Kind() == "heredoc_body" {
				visit(c)
				continue
			}
			if !phpStringPart[c.Kind()] {
				flush()
				continue
			}
			sp, ep := c.StartPosition(), c.EndPosition()
			if start == nil {
				start = &sp
			}
			end = &ep
		}
	}
	visit(n)
	flush()
	return out
}

// buildSpans walks the whole tree and maps each node's kind to a color
// ("php."+kind), colors the text of the interpolated strings part by part,
// and then resolves the result into the sorted, non-overlapping form
// syntax.Parser promises.
func (p *phpParser) buildSpans(ctx context.Context) []highlight.Span {
	if p.tree == nil {
		return nil
	}

	var raw []highlight.Span
	cursor := p.tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		if phpInterpolated[n.Kind()] {
			raw = append(raw, stringPartSpans(n)...)
			return // its code is colored as the walk goes into it
		}
		style, ok := theme.CodeColors["php."+n.Kind()]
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
