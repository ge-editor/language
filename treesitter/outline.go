//go:build cts

package treesitter

import (
	"context"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/ge-editor/editorleaf/syntax"
)

// buildOutline collects the regions of tree that isScope accepts as
// syntax.Scope values, for Sticky Scroll (syntax.OutlineProvider).
//
// The walk is pre-order, so the result is sorted by HeaderRow with an outer
// scope before the scopes it contains. Only the outermost scope is kept for a
// row, so one row is never listed twice.
//
// A node whose end is at column 0 of a later row (a Markdown section ends
// where the next heading starts) ends on the row before it. It returns nil
// if ctx is cancelled.
func buildOutline(ctx context.Context, tree *ts.Tree, isScope func(*ts.Node) bool) []syntax.Scope {
	if tree == nil {
		return nil
	}

	var out []syntax.Scope
	cursor := tree.RootNode().Walk()
	defer cursor.Close()

	walk(ctx, cursor, func(n *ts.Node) {
		if !n.IsNamed() || !isScope(n) {
			return
		}
		sp, ep := n.StartPosition(), n.EndPosition()
		s := syntax.Scope{HeaderRow: int(sp.Row), EndRow: int(ep.Row)}
		if ep.Column == 0 && s.EndRow > s.HeaderRow {
			s.EndRow--
		}
		if k := len(out); k > 0 && out[k-1].HeaderRow == s.HeaderRow {
			return // the outer one stays
		}
		out = append(out, s)
	})
	if ctx.Err() != nil {
		return nil
	}
	return out
}

// kindIn returns an isScope function that accepts the given node kinds.
func kindIn(kinds ...string) func(*ts.Node) bool {
	set := make(map[string]struct{}, len(kinds))
	for _, k := range kinds {
		set[k] = struct{}{}
	}
	return func(n *ts.Node) bool {
		_, ok := set[n.Kind()]
		return ok
	}
}
