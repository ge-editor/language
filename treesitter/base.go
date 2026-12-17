//go:build cts

package treesitter

import (
	"context"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
)

// tsParser is what every parser of this package shares: the tree-sitter
// parser and tree, the incremental parse that a newer change cancels, the
// spans and the Sticky Scroll outline. A language parser embeds it and gives
// its grammar, the nodes of its outline and how its tree is colored (build,
// which reads p.tree).
//
// It implements syntax.Parser, syntax.BatchEditor and
// syntax.OutlineProvider. Only the Worker goroutine uses it.
type tsParser struct {
	lang   *ts.Language
	name   string              // of the grammar, for messages
	scopes func(*ts.Node) bool // the nodes of Sticky Scroll
	build  func(ctx context.Context, src []byte) []highlight.Span

	parser *ts.Parser
	tree   *ts.Tree // nil until the first Parse
	spans  []highlight.Span

	outline []syntax.Scope // Sticky Scroll regions; see Outline
}

// init makes the tree-sitter parser of lang. The grammar is fixed and
// known-good at compile time, so SetLanguage can only fail from a packaging
// mistake (an ABI mismatch between go-tree-sitter and the grammar); there is
// no sensible fallback, so it fails loudly instead of returning a parser that
// never produces a tree.
func (p *tsParser) init(lang *ts.Language, name string, scopes func(*ts.Node) bool,
	build func(ctx context.Context, src []byte) []highlight.Span,
) {
	parser := ts.NewParser()
	if err := parser.SetLanguage(lang); err != nil {
		panic("treesitter: SetLanguage(" + name + ") failed: " + err.Error())
	}
	p.lang, p.name, p.scopes, p.build, p.parser = lang, name, scopes, build, parser
}

// Parse implements syntax.Parser: a parse from scratch.
func (p *tsParser) Parse(ctx context.Context, src []byte) {
	p.replaceTree(p.parseWithCancel(ctx, src, nil))
	p.update(ctx, src)
}

// Edit implements syntax.Parser: one edit, then a parse.
func (p *tsParser) Edit(ctx context.Context, e syntax.Edit, src []byte) {
	p.ApplyEdit(e)
	p.Reparse(ctx, src)
}

// ApplyEdit implements syntax.BatchEditor: the edit is recorded on the
// tree, which the next Reparse uses as the base of an incremental parse.
// Before the first parse there is no tree, and nothing to record.
func (p *tsParser) ApplyEdit(e syntax.Edit) {
	if p.tree == nil {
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
}

// Reparse implements syntax.BatchEditor: an incremental parse of src on the
// tree that received every ApplyEdit since the last parse. A cancelled
// parse keeps that edited tree, so the next Reparse (with the next edits)
// starts from it again.
func (p *tsParser) Reparse(ctx context.Context, src []byte) {
	if p.tree == nil {
		p.Parse(ctx, src)
		return
	}
	p.replaceTree(p.parseWithCancel(ctx, src, p.tree))
	p.update(ctx, src)
}

// update rebuilds the spans and the outline from the tree, unless ctx was
// cancelled (then the previous ones stay).
func (p *tsParser) update(ctx context.Context, src []byte) {
	if ctx.Err() != nil {
		return
	}
	spans := p.build(ctx, src)
	if ctx.Err() != nil {
		return
	}
	p.spans = spans
	if p.scopes != nil {
		if o := buildOutline(ctx, p.tree, p.scopes); ctx.Err() == nil {
			p.outline = o
		}
	}
}

// Spans implements syntax.Parser.
func (p *tsParser) Spans() []highlight.Span { return p.spans }

// Outline implements syntax.OutlineProvider.
func (p *tsParser) Outline() []syntax.Scope { return p.outline }

// Close implements syntax.Parser: the tree and the C parser are freed
// (go-tree-sitter has no finalizers). Calling it again does nothing.
func (p *tsParser) Close() {
	p.replaceTree(nil)
	closeParser(&p.parser)
}

// replaceTree installs next as p.tree, closing whatever was there before.
// The old tree is the base of an incremental parse, so it must still be
// valid when parseWithCancel runs: do not Close it yourself first.
func (p *tsParser) replaceTree(next *ts.Tree) {
	if p.tree != nil && p.tree != next {
		p.tree.Close()
	}
	p.tree = next
}

// parseWithCancel parses src (on old, nil for a parse from scratch),
// stopping early when ctx is done.
//
// With go-tree-sitter v0.25.0, ParseWithOptions takes a read callback, not
// src itself; cancelling is only possible through
// ParseOptions.ProgressCallback (Parse(text, oldTree) cannot be stopped).
func (p *tsParser) parseWithCancel(ctx context.Context, src []byte, old *ts.Tree) *ts.Tree {
	// tree-sitter takes what it needs from the remainder of src and calls
	// again for more.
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
		// Cancelled (or failed). The parser cannot safely be used again
		// (see recoverAfterCancel): replace it, and keep the tree we have
		// (old) rather than losing the highlighting; the next parse
		// starts from it.
		p.parser = recoverAfterCancel(p.parser, p.lang, p.name)
		return old
	}
	return t
}
