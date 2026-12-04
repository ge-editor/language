package org

import "github.com/ge-editor/editorleaf/syntax"

// View is what the cycling commands need of an editor (editorleaf.Editorleaf
// is one): the ranges that fold, which are folded, and the cursor.
type View interface {
	Folds() []syntax.Fold
	IsFolded(f syntax.Fold) bool
	ApplyFolds(fold, unfold []syntax.Fold)
	CursorRowIndex() int
}

// Cycle cycles the visibility of the subtree of the headline on the cursor's
// row, as Tab does in Org:
//
//	FOLDED -> CHILDREN -> SUBTREE -> FOLDED
//
// FOLDED shows the headline only; CHILDREN its text and the headlines of its
// children; SUBTREE everything under it (the drawers stay folded). A
// headline without children goes from FOLDED to SUBTREE. The state is told
// by what is folded now. It returns the name of the new state, "" when the
// headline has nothing under it.
func Cycle(v View) string {
	row := v.CursorRowIndex()
	folds := v.Folds()
	subtree, ok := find(folds, row, FoldSubtree)
	if !ok {
		return ""
	}
	body, hasBody := find(folds, row, FoldBody)

	var inner, children, drawers []syntax.Fold // in the subtree
	childEnd := -1
	for _, f := range folds {
		if f.Start <= subtree.Start || f.Start > subtree.End {
			continue
		}
		switch f.Kind {
		case FoldSubtree:
			if f.Start > childEnd {
				children = append(children, f)
				childEnd = f.End
			}
			inner = append(inner, f)
		case FoldBody, FoldBlock:
			inner = append(inner, f)
		case FoldDrawer:
			drawers = append(drawers, f)
		}
	}
	// A child with nothing under it has no range: the subtree still has
	// children when its text does not reach its end.
	hasChildren := len(children) > 0 || (hasBody && body.End < subtree.End) || (!hasBody && headlineInside(folds, subtree))

	folded := v.IsFolded(subtree) || (hasBody && v.IsFolded(body))
	switch {
	case folded && hasChildren:
		// CHILDREN: the text, and the children folded.
		unfold := append([]syntax.Fold{subtree}, inner...)
		if hasBody {
			unfold = append(unfold, body)
		}
		v.ApplyFolds(nil, unfold)
		var fold []syntax.Fold
		fold = append(fold, children...)
		fold = append(fold, drawersIn(drawers, row, bodyEnd(body, hasBody, row))...)
		v.ApplyFolds(fold, nil)
		return "CHILDREN"

	case folded:
		v.ApplyFolds(drawers, append([]syntax.Fold{subtree, body}, inner...))
		return "SUBTREE (NO CHILDREN)"

	case anyFolded(v, inner):
		v.ApplyFolds(drawers, inner)
		return "SUBTREE"
	}
	v.ApplyFolds([]syntax.Fold{subtree}, nil)
	return "FOLDED"
}

// GlobalCycle cycles the visibility of the whole document, as S-Tab does in
// Org:
//
//	OVERVIEW -> CONTENTS -> SHOW ALL -> OVERVIEW
//
// OVERVIEW shows the top headlines; CONTENTS every headline; SHOW ALL
// everything but the drawers. It returns the name of the new state, "" when
// the document has no headline.
func GlobalCycle(v View) string {
	folds := v.Folds()
	top := topLevel(folds)
	var tops, bodies, outline, drawers []syntax.Fold
	for _, f := range folds {
		switch f.Kind {
		case FoldSubtree:
			outline = append(outline, f)
			if f.Level == top {
				tops = append(tops, f)
			}
		case FoldBody:
			outline = append(outline, f)
			bodies = append(bodies, f)
		case FoldDrawer:
			drawers = append(drawers, f)
		case FoldBlock:
			outline = append(outline, f)
		}
	}
	if len(tops)+len(bodies) == 0 {
		return ""
	}

	switch {
	case allFolded(v, tops) && len(tops) > 0:
		v.ApplyFolds(nil, outline)
		v.ApplyFolds(append(bodies, drawers...), nil)
		return "CONTENTS"
	case allFolded(v, bodies) && len(bodies) > 0 && !anyFolded(v, tops):
		v.ApplyFolds(drawers, outline)
		return "SHOW ALL"
	}
	v.ApplyFolds(nil, outline)
	v.ApplyFolds(append(tops, drawers...), nil)
	return "OVERVIEW"
}

func find(folds []syntax.Fold, row int, kind string) (syntax.Fold, bool) {
	for _, f := range folds {
		if f.Start == row && f.Kind == kind {
			return f, true
		}
		if f.Start > row {
			break
		}
	}
	return syntax.Fold{}, false
}

// headlineInside reports whether a headline (a subtree or text range) begins
// inside s, after its header.
func headlineInside(folds []syntax.Fold, s syntax.Fold) bool {
	for _, f := range folds {
		if (f.Kind == FoldSubtree || f.Kind == FoldBody) && f.Start > s.Start && f.Start <= s.End {
			return true
		}
	}
	return false
}

// bodyEnd is the last row of the text of the headline on row.
func bodyEnd(body syntax.Fold, ok bool, row int) int {
	if ok {
		return body.End
	}
	return row
}

// drawersIn returns the drawers in the rows after from up to to.
func drawersIn(drawers []syntax.Fold, from, to int) []syntax.Fold {
	var out []syntax.Fold
	for _, d := range drawers {
		if d.Start > from && d.Start <= to {
			out = append(out, d)
		}
	}
	return out
}

func anyFolded(v View, folds []syntax.Fold) bool {
	for _, f := range folds {
		if v.IsFolded(f) {
			return true
		}
	}
	return false
}

func allFolded(v View, folds []syntax.Fold) bool {
	for _, f := range folds {
		if !v.IsFolded(f) {
			return false
		}
	}
	return true
}
