package org

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Table formulas: "#+TBLFM:" lines under a table (C-c C-c on them, C-c *
// in the table). A subset of Org's Calc formulas:
//
//	$3=$1*$2                 a column formula: every row below the first
//	                         rule (every row without a rule)
//	@2$3=$1+1                a field formula (after the column formulas)
//	@>$3=vsum(@2..@-1)       a range in a function
//	$4=round($3/$2, 2);%.2f  a format after ";": printf (%.2f, %d, %g) or
//	                         Calc's fN (N decimals)
//
// References: @N (the Nth row, rules not counted), @< @> (the first, the last
// row), @-N @+N (relative), @I @II (the row after the first, the second
// rule), $N $< $> $-N $+N for the columns. A missing part is the row or
// column of the field computed. Ranges A..B go to vsum, vmean, vmin, vmax,
// vcount. Functions: abs, sqrt, exp, ln, floor, ceil, round(x[, n]),
// min(...), max(...). Operators: + - * / ^ and parentheses. An empty field
// is 0; a field that is not a number gives #ERROR, as does a reference out
// of the table.

// ErrNoFormula: C-c * on a table without a #+TBLFM: line.
var ErrNoFormula = errors.New("The table has no #+TBLFM: line")

// isTBLFM reports whether row is a "#+TBLFM:" line.
func isTBLFM(row []byte) bool {
	t := bytes.TrimLeft(row, " \t")
	return len(t) >= 8 && strings.EqualFold(string(t[:8]), "#+TBLFM:")
}

// IsTBLFM reports whether row is a "#+TBLFM:" line.
func IsTBLFM(row []byte) bool { return isTBLFM(row) }

// formulaTable finds the table of row (in it, or on one of its #+TBLFM:
// lines) and its formulas.
func formulaTable(rows [][]byte, row int) (start, end int, formulas []string, ok bool) {
	r := row
	for r >= 0 && r < len(rows) && isTBLFM(rows[r]) {
		r--
	}
	start, end, ok = tableRange(rows, r)
	if !ok {
		return 0, 0, nil, false
	}
	for i := end; i < len(rows) && isTBLFM(rows[i]); i++ {
		t := bytes.TrimLeft(rows[i], " \t")
		for _, f := range strings.Split(string(t[8:]), "::") {
			if f = strings.TrimSpace(f); f != "" {
				formulas = append(formulas, f)
			}
		}
	}
	return start, end, formulas, true
}

// calcTable is the table formulas work on.
type calcTable struct {
	cells    [][]string // the data rows (rules left out), cells trimmed
	ruleRows []int      // for each rule, the index of the data row after it
}

// RecalcTable computes the formulas of the table the cursor is in, or
// under which it is (C-c C-c on #+TBLFM:, C-c * in the table), and aligns
// the table.
func RecalcTable(rows [][]byte, row, col int) (Edit, error) {
	start, end, formulas, ok := formulaTable(rows, row)
	if !ok {
		return Edit{}, ErrNotTable
	}
	if len(formulas) == 0 {
		return Edit{}, ErrNoFormula
	}

	t := &calcTable{}
	var dataRows []int // the row of each data row
	for r := start; r < end; r++ {
		tr := bytes.TrimLeft(rows[r], " \t")
		if isRule(tr) {
			t.ruleRows = append(t.ruleRows, len(t.cells))
			continue
		}
		t.cells = append(t.cells, cells(tr))
		dataRows = append(dataRows, r)
	}
	if len(t.cells) == 0 {
		return Edit{}, ErrNotTable
	}
	ncols := 0
	for _, c := range t.cells {
		ncols = max(ncols, len(c))
	}
	for i := range t.cells {
		for len(t.cells[i]) < ncols {
			t.cells[i] = append(t.cells[i], "")
		}
	}

	// Column formulas first, then the field formulas.
	var errs []string
	for pass := 0; pass < 2; pass++ {
		for _, f := range formulas {
			lhs, rhs, ok := strings.Cut(f, "=")
			if !ok {
				errs = append(errs, f)
				continue
			}
			lhs = strings.TrimSpace(lhs)
			expr, format, _ := strings.Cut(rhs, ";")
			isColumn := strings.HasPrefix(lhs, "$")
			if (pass == 0) != isColumn {
				continue
			}
			if isColumn {
				c, err := t.column(lhs[1:], -1)
				if err != nil {
					errs = append(errs, f)
					continue
				}
				first := 0
				if len(t.ruleRows) > 0 {
					first = t.ruleRows[0]
				}
				for r := first; r < len(t.cells); r++ {
					t.cells[r][c] = t.compute(expr, format, r, c)
				}
				continue
			}
			r, c, err := t.field(lhs)
			if err != nil {
				errs = append(errs, f)
				continue
			}
			t.cells[r][c] = t.compute(expr, format, r, c)
		}
	}

	// Write the cells back and align.
	work := copyRows(rows, 0, len(rows))
	for k, r := range dataRows {
		_, at := indentOf(work[r])
		work[r] = []byte(string(work[r][:at]) + "| " + strings.Join(t.cells[k], " | ") + " |")
	}
	work = append(append(work[:start:start], alignTable(work, start, end)...), work[end:]...)
	e := diffEdit(rows, work)
	e.CursorRow, e.CursorCol = row, min(col, len(work[row]))
	if len(errs) > 0 {
		return e, fmt.Errorf("Cannot read the formula %s", strings.Join(errs, ", "))
	}
	return e, nil
}

// compute evaluates expr for the field (r, c) and formats the result.
func (t *calcTable) compute(expr, format string, r, c int) string {
	p := &calcParser{s: strings.TrimSpace(expr), t: t, row: r, col: c}
	v, err := p.parse()
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return "#ERROR"
	}
	return formatNumber(v, strings.TrimSpace(format))
}

// formatNumber writes v: with a printf format ("%.2f"), Calc's fN, or as
// it is (an integer without decimals, at most 12 significant digits).
func formatNumber(v float64, format string) string {
	switch {
	case strings.HasPrefix(format, "%"):
		if strings.HasSuffix(format, "d") {
			return fmt.Sprintf(format, int64(math.Round(v)))
		}
		return fmt.Sprintf(format, v)
	case len(format) > 1 && format[0] == 'f':
		if n, err := strconv.Atoi(format[1:]); err == nil {
			return strconv.FormatFloat(v, 'f', n, 64)
		}
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'g', 12, 64)
}

// column reads a column reference without "$" (N, <, >, +N, -N) relative to
// the column cur (-1: none).
func (t *calcTable) column(s string, cur int) (int, error) {
	n := len(t.cells[0])
	return refIndex(s, cur, n)
}

// row reads a row reference without "@" (N, <, >, +N, -N, I, II, I+N)
// relative to the row cur.
func (t *calcTable) row(s string, cur int) (int, error) {
	if strings.HasPrefix(s, "I") {
		k := 0
		for k < len(s) && s[k] == 'I' {
			k++
		}
		if k > len(t.ruleRows) {
			return 0, errors.New("no such rule")
		}
		base := t.ruleRows[k-1]
		if k < len(s) {
			off, err := strconv.Atoi(s[k:])
			if err != nil {
				return 0, err
			}
			base += off
		}
		if base < 0 || base >= len(t.cells) {
			return 0, errors.New("out of the table")
		}
		return base, nil
	}
	return refIndex(s, cur, len(t.cells))
}

// refIndex reads N (1 based), <, >, +N, -N for n items, relative to cur.
func refIndex(s string, cur, n int) (int, error) {
	var i int
	switch {
	case s == "<":
		i = 0
	case s == ">":
		i = n - 1
	case strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-"):
		if cur < 0 {
			return 0, errors.New("a relative reference with nothing to be relative to")
		}
		off, err := strconv.Atoi(s)
		if err != nil {
			return 0, err
		}
		i = cur + off
	default:
		k, err := strconv.Atoi(s)
		if err != nil {
			return 0, err
		}
		i = k - 1
	}
	if i < 0 || i >= n {
		return 0, errors.New("out of the table")
	}
	return i, nil
}

// field reads "@R$C" (both parts needed).
func (t *calcTable) field(s string) (int, int, error) {
	if !strings.HasPrefix(s, "@") {
		return 0, 0, errors.New("not a field")
	}
	rs, cs, ok := strings.Cut(s[1:], "$")
	if !ok {
		return 0, 0, errors.New("not a field")
	}
	r, err := t.row(rs, -1)
	if err != nil {
		return 0, 0, err
	}
	c, err := t.column(cs, -1)
	return r, c, err
}

// ---- Expressions ----

type calcParser struct {
	s        string
	pos      int
	t        *calcTable
	row, col int // the field computed
}

var errSyntax = errors.New("syntax error")

func (p *calcParser) parse() (float64, error) {
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	p.space()
	if p.pos != len(p.s) {
		return 0, errSyntax
	}
	return v, nil
}

func (p *calcParser) space() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

func (p *calcParser) peek() byte {
	p.space()
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

func (p *calcParser) expr() (float64, error) {
	v, err := p.term()
	for err == nil {
		switch p.peek() {
		case '+':
			p.pos++
			w, e := p.term()
			v, err = v+w, e
		case '-':
			p.pos++
			w, e := p.term()
			v, err = v-w, e
		default:
			return v, nil
		}
	}
	return 0, err
}

func (p *calcParser) term() (float64, error) {
	v, err := p.power()
	for err == nil {
		switch p.peek() {
		case '*':
			p.pos++
			w, e := p.power()
			v, err = v*w, e
		case '/':
			p.pos++
			w, e := p.power()
			if e == nil && w == 0 {
				return 0, errors.New("division by zero")
			}
			v, err = v/w, e
		default:
			return v, nil
		}
	}
	return 0, err
}

func (p *calcParser) power() (float64, error) {
	v, err := p.unary()
	if err != nil {
		return 0, err
	}
	if p.peek() == '^' {
		p.pos++
		w, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(v, w), nil
	}
	return v, nil
}

func (p *calcParser) unary() (float64, error) {
	if p.peek() == '-' {
		p.pos++
		v, err := p.unary()
		return -v, err
	}
	if p.peek() == '+' {
		p.pos++
	}
	return p.primary()
}

func (p *calcParser) primary() (float64, error) {
	c := p.peek()
	switch {
	case c == '(':
		p.pos++
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errSyntax
		}
		p.pos++
		return v, nil
	case c == '@' || c == '$':
		vals, isRange, err := p.ref()
		if err != nil {
			return 0, err
		}
		if isRange {
			return 0, errors.New("a range outside of a function")
		}
		return vals[0], nil
	case c >= '0' && c <= '9' || c == '.':
		start := p.pos
		for p.pos < len(p.s) && (p.s[p.pos] >= '0' && p.s[p.pos] <= '9' || p.s[p.pos] == '.' ||
			p.s[p.pos] == 'e' || p.s[p.pos] == 'E' ||
			(p.s[p.pos] == '-' || p.s[p.pos] == '+') && p.pos > start && (p.s[p.pos-1] == 'e' || p.s[p.pos-1] == 'E')) {
			p.pos++
		}
		return strconv.ParseFloat(p.s[start:p.pos], 64)
	case c >= 'a' && c <= 'z':
		return p.call()
	}
	return 0, errSyntax
}

// call reads "name(args)".
func (p *calcParser) call() (float64, error) {
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z') {
		p.pos++
	}
	name := p.s[start:p.pos]
	if p.peek() != '(' {
		return 0, errSyntax
	}
	p.pos++
	var args []float64
	if p.peek() != ')' {
		for {
			// A range gives its values; a field is part of an expression.
			isRange := false
			if c := p.peek(); c == '@' || c == '$' {
				save := p.pos
				vals, r, err := p.ref()
				if err != nil {
					return 0, err
				}
				if r && (p.peek() == ',' || p.peek() == ')') {
					args, isRange = append(args, vals...), true
				} else {
					p.pos = save
				}
			}
			if !isRange {
				v, err := p.expr()
				if err != nil {
					return 0, err
				}
				args = append(args, v)
			}
			if p.peek() == ',' {
				p.pos++
				continue
			}
			if p.peek() == ')' {
				break
			}
			return 0, errSyntax
		}
	}
	p.pos++

	one := func(f func(float64) float64) (float64, error) {
		if len(args) != 1 {
			return 0, fmt.Errorf("%s takes one argument", name)
		}
		return f(args[0]), nil
	}
	switch name {
	case "vsum":
		s := 0.0
		for _, a := range args {
			s += a
		}
		return s, nil
	case "vmean":
		if len(args) == 0 {
			return 0, errors.New("vmean of nothing")
		}
		s := 0.0
		for _, a := range args {
			s += a
		}
		return s / float64(len(args)), nil
	case "vmin", "min", "vmax", "max":
		if len(args) == 0 {
			return 0, fmt.Errorf("%s of nothing", name)
		}
		v := args[0]
		for _, a := range args[1:] {
			if name == "vmin" || name == "min" {
				v = math.Min(v, a)
			} else {
				v = math.Max(v, a)
			}
		}
		return v, nil
	case "vcount":
		return float64(len(args)), nil
	case "abs":
		return one(math.Abs)
	case "sqrt":
		return one(math.Sqrt)
	case "exp":
		return one(math.Exp)
	case "ln":
		return one(math.Log)
	case "floor":
		return one(math.Floor)
	case "ceil":
		return one(math.Ceil)
	case "round":
		switch len(args) {
		case 1:
			return math.Round(args[0]), nil
		case 2:
			m := math.Pow(10, args[1])
			return math.Round(args[0]*m) / m, nil
		}
		return 0, errors.New("round takes one or two arguments")
	}
	return 0, fmt.Errorf("unknown function %s", name)
}

// ref reads a field ("@2$3", "$1", "@-1") or a range ("@2..@-1",
// "@2$1..@4$2", "$1..$3") and returns its values.
func (p *calcParser) ref() (vals []float64, isRange bool, err error) {
	r1, c1, err := p.oneRef()
	if err != nil {
		return nil, false, err
	}
	if !strings.HasPrefix(p.s[p.pos:], "..") {
		v, err := p.t.value(r1, c1)
		return []float64{v}, false, err
	}
	p.pos += 2
	r2, c2, err := p.oneRef()
	if err != nil {
		return nil, false, err
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			if strings.TrimSpace(p.t.cells[r][c]) == "" {
				continue // an empty field is no value of a range
			}
			v, err := p.t.value(r, c)
			if err != nil {
				return nil, false, err
			}
			vals = append(vals, v)
		}
	}
	return vals, true, nil
}

// oneRef reads one reference: "@R$C", "@R" or "$C".
func (p *calcParser) oneRef() (int, int, error) {
	r, c := p.row, p.col
	read := func() string {
		start := p.pos
		for p.pos < len(p.s) {
			ch := p.s[p.pos]
			if ch >= '0' && ch <= '9' || ch == '<' || ch == '>' || ch == 'I' ||
				(ch == '+' || ch == '-') && (p.pos == start || p.s[p.pos-1] == 'I') {
				p.pos++
				continue
			}
			break
		}
		return p.s[start:p.pos]
	}
	var err error
	if p.pos < len(p.s) && p.s[p.pos] == '@' {
		p.pos++
		if r, err = p.t.row(read(), p.row); err != nil {
			return 0, 0, err
		}
	}
	if p.pos < len(p.s) && p.s[p.pos] == '$' {
		p.pos++
		if c, err = p.t.column(read(), p.col); err != nil {
			return 0, 0, err
		}
	}
	return r, c, nil
}

// value is the number in a field: 0 when it is empty.
func (t *calcTable) value(r, c int) (float64, error) {
	s := strings.TrimSpace(t.cells[r][c])
	if s == "" {
		return 0, nil
	}
	s = strings.TrimSuffix(strings.ReplaceAll(s, ",", ""), "%")
	return strconv.ParseFloat(s, 64)
}
