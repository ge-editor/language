package lint

import "testing"

func TestLineRange(t *testing.T) {
	src := []byte("<?php\n    $a = ;\r\n\n\tfoo();")
	for _, c := range []struct {
		line            int
		start, end, row int
	}{
		{0, 0, 5, 0},
		{1, 4, 10, 1}, // without the indentation and the \r
		{2, 0, 0, 2},  // blank: a point
		{3, 1, 7, 3},
		{9, 1, 7, 3}, // past the end: the last row
	} {
		s, e, r := LineRange(src, c.line)
		if s != c.start || e != c.end || r != c.row {
			t.Errorf("LineRange(%d) = %d %d %d, want %d %d %d", c.line, s, e, r, c.start, c.end, c.row)
		}
	}
}
