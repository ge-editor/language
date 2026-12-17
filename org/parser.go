package org

import (
	"bytes"
	"context"

	"github.com/ge-editor/editorleaf/embed"
	"github.com/ge-editor/editorleaf/highlight"
	"github.com/ge-editor/editorleaf/syntax"
)

func init() {
	syntax.Register("org", NewParser)
	syntax.RegisterFolder("org", Folds)
	syntax.RegisterStartupFolder("org", StartupFolds)
	syntax.RegisterConcealer("org", ConcealLinks)
	// The inline images ("[[file:a.png]]" alone on a row) are shown in the
	// editor (see editorleaf/embed).
	embed.RegisterDetector("org", embed.OrgImage)
	// Their width: "#+ATTR_ORG: :width 300" above the link.
	embed.RegisterAttributes("org", embed.OrgAttributes)
}

// parser is the syntax.Parser of Org. An edit parses the whole text again:
// the parse is one pass over the lines.
type parser struct {
	spans   []highlight.Span
	outline []syntax.Scope
}

// NewParser is the syntax.Factory of Org.
func NewParser() syntax.Parser { return &parser{} }

func (p *parser) Parse(ctx context.Context, src []byte) {
	rows := bytes.Split(src, []byte("\n"))
	d := Parse(rows)
	if ctx.Err() != nil {
		return
	}
	p.spans = Spans(d, rows)
	p.outline = p.outline[:0]
	for _, h := range d.Headlines {
		p.outline = append(p.outline, syntax.Scope{HeaderRow: h.Row, EndRow: h.End})
	}
}

func (p *parser) Edit(ctx context.Context, _ syntax.Edit, src []byte) { p.Parse(ctx, src) }

// ApplyEdit implements syntax.BatchEditor: there is no tree to edit.
func (p *parser) ApplyEdit(syntax.Edit) {}

// Reparse implements syntax.BatchEditor: a batch of edits is one parse of
// the whole text, not one per edit.
func (p *parser) Reparse(ctx context.Context, src []byte) { p.Parse(ctx, src) }

func (p *parser) Spans() []highlight.Span { return p.spans }

// Outline implements syntax.OutlineProvider: the subtrees, for Sticky
// Scroll.
func (p *parser) Outline() []syntax.Scope { return p.outline }

func (p *parser) Close() {}
