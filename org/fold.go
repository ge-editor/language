package org

import (
	"strings"

	"github.com/ge-editor/editorleaf/syntax"
)

// The kinds of the ranges that fold (syntax.Fold.Kind).
const (
	FoldSubtree = "subtree" // a headline and everything under it
	FoldBody    = "body"    // the text of a headline, before its first child
	FoldDrawer  = "drawer"  // a drawer, from the row after :NAME: to :END:
	FoldBlock   = "block"   // a block, from the row after #+BEGIN_ to #+END_
)

// Folds is the syntax.Folder of Org: for every headline its subtree (Level:
// its level) and its text (Level: its level), and every drawer and block
// (Level 0: no level). Ranges without a row to hide are left out.
func Folds(rows [][]byte) []syntax.Fold {
	return DocFolds(Parse(rows))
}

// DocFolds returns the ranges that fold of d.
func DocFolds(d *Doc) []syntax.Fold {
	var folds []syntax.Fold
	add := func(f syntax.Fold) {
		// The blank rows at the end of the document are not part of the
		// ranges: the last headline of a file that ends with a newline
		// would show "..." for nothing.
		if f.End == len(d.Lines)-1 {
			for f.End > f.Start && d.Lines[f.End].Blank {
				f.End--
			}
		}
		if f.End > f.Start {
			folds = append(folds, f)
		}
	}
	open := -1
	openKind := ""
	for i, l := range d.Lines {
		switch l.Kind {
		case LineHeadline:
			h := d.Headlines[l.Headline]
			add(syntax.Fold{Start: h.Row, End: h.End, Kind: FoldSubtree, Level: h.Level})
			body := h.End
			if l.Headline+1 < len(d.Headlines) && d.Headlines[l.Headline+1].Row <= h.End {
				body = d.Headlines[l.Headline+1].Row - 1 // before the first child
			}
			add(syntax.Fold{Start: h.Row, End: body, Kind: FoldBody, Level: h.Level})
		case LineDrawerBegin:
			open, openKind = i, FoldDrawer
		case LineBlockBegin:
			open, openKind = i, FoldBlock
		case LineDrawerEnd, LineBlockEnd:
			if open >= 0 {
				add(syntax.Fold{Start: open, End: i, Kind: openKind})
			}
			open = -1
		}
	}
	return folds
}

// StartupFolds is the syntax.StartupFolder of Org: what #+STARTUP: asks for.
//
//	overview          the top headlines only
//	content           every headline, no text
//	showNlevels       the headlines of the levels 1 to N (show2levels ...)
//	showall           everything but the drawers
//	showeverything    everything (the default)
//
// Except with showeverything, the drawers are folded.
//
// asked is true when #+STARTUP: has one of these words (even
// showeverything): the file is then always shown as it asks, not as it was
// left (the saved folds are not restored).
func StartupFolds(rows [][]byte, folds []syntax.Fold) (out []syntax.Fold, asked bool) {
	d := Parse(rows)
	mode := "showeverything"
	for _, w := range d.Startup {
		switch w = strings.ToLower(w); {
		case w == "overview", w == "fold", w == "content", w == "showall", w == "nofold", w == "showeverything":
			mode, asked = w, true
		case strings.HasPrefix(w, "show") && strings.HasSuffix(w, "levels"):
			mode, asked = w, true
		}
	}
	switch mode {
	case "fold":
		mode = "overview"
	case "nofold":
		mode = "showall"
	}
	if mode == "showeverything" {
		return nil, asked
	}

	top := topLevel(folds)
	for _, f := range folds {
		switch {
		case f.Kind == FoldDrawer:
			out = append(out, f)
		case mode == "overview" && f.Kind == FoldSubtree && f.Level == top:
			out = append(out, f)
		case mode == "content" && f.Kind == FoldBody:
			out = append(out, f)
		case strings.HasPrefix(mode, "show") && strings.HasSuffix(mode, "levels") && f.Kind == FoldSubtree:
			n := 0
			for _, c := range strings.TrimSuffix(strings.TrimPrefix(mode, "show"), "levels") {
				if c < '0' || c > '9' {
					n = 0
					break
				}
				n = n*10 + int(c-'0')
			}
			if n > 0 && f.Level == top+n-1 {
				out = append(out, f)
			}
		}
	}
	return out, asked
}

// topLevel is the level of the outermost headlines (1 unless the document
// begins deeper).
func topLevel(folds []syntax.Fold) int {
	top := 0
	for _, f := range folds {
		if f.Kind == FoldSubtree && (top == 0 || f.Level < top) {
			top = f.Level
		}
	}
	return max(top, 1)
}
