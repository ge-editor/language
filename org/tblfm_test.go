package org

import (
	"strings"
	"testing"
)

func TestRecalcTable(t *testing.T) {
	src := `| Item  | Qty | Price | Total |
|-------+-----+-------+-------|
| apple |   3 |   1.5 |       |
| pear  |   2 |  2.25 |       |
| ;bad  |     |     1 |       |
|-------+-----+-------+-------|
| Sum   |     |       |       |
#+TBLFM: $4=$2*$3;%.2f::@>$4=vsum(@I..@II-1);%.2f::@>$2=vsum(@2..@-1)
after`
	rows := rowsOf(src)
	e, err := RecalcTable(rows, 7, 3) // on #+TBLFM:
	if err != nil {
		t.Fatal(err)
	}
	got := apply(rows, e)
	want := `| Item  | Qty | Price | Total |
|-------+-----+-------+-------|
| apple |   3 |   1.5 |  4.50 |
| pear  |   2 |  2.25 |  4.50 |
| ;bad  |     |     1 |  0.00 |
|-------+-----+-------+-------|
| Sum   |   5 |       |  9.00 |
#+TBLFM: $4=$2*$3;%.2f::@>$4=vsum(@I..@II-1);%.2f::@>$2=vsum(@2..@-1)
after`
	if got != want {
		t.Fatalf("got:\n%s", got)
	}
	if e.CursorRow != 7 {
		t.Fatalf("cursor %d", e.CursorRow)
	}
	// From inside the table, the same.
	if e2, err := RecalcTable(rows, 2, 3); err != nil || apply(rows, e2) != want {
		t.Fatalf("from the table: %v", err)
	}
}

func TestFormulas(t *testing.T) {
	for _, tc := range []struct{ formula, want string }{
		{"$3=$1+$2", "| 2 | 3 | 5 |"},
		{"$3=$1-$2*2^2", "| 2 | 3 | -10 |"},
		{"$3=($1+$2)/4", "| 2 | 3 | 1.25 |"},
		{"$3=$1/0", "| 2 | 3 | #ERROR |"},
		{"$3=round($2/$1)", "| 2 | 3 | 2 |"},
		{"$3=round(10/3, 2)", "| 2 | 3 | 3.33 |"},
		{"$3=max($1, $2, 7)", "| 2 | 3 | 7 |"},
		{"$3=vmean($1..$2);f1", "| 2 | 3 | 2.5 |"},
		{"$3=$-1*10", "| 2 | 3 | 30 |"},
		{"$3=sqrt(-1)", "| 2 | 3 | #ERROR |"},
		{"$3=x", "| 2 | 3 | #ERROR |"},
	} {
		rows := rowsOf("| 2 | 3 |  |\n#+TBLFM: " + tc.formula)
		e, err := RecalcTable(rows, 0, 0)
		if err != nil {
			t.Errorf("%s: %v", tc.formula, err)
			continue
		}
		got := strings.Split(apply(rows, e), "\n")[0]
		if strings.Join(strings.Fields(got), " ") != tc.want {
			t.Errorf("%s: %s", tc.formula, got)
		}
	}
	if _, err := RecalcTable(rowsOf("| a |"), 0, 0); err != ErrNoFormula {
		t.Errorf("no formula: %v", err)
	}
	rows := rowsOf("| 1 |\n#+TBLFM: nonsense")
	if _, err := RecalcTable(rows, 0, 0); err == nil {
		t.Error("a formula without = is an error")
	}
}
