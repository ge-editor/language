// Package lint is the interface of the checkers that are not language
// servers: a command such as `php -l` that reads the text of a buffer and
// reports its errors.
//
// A language mode (gecore lang.Mode) that has one implements Provider; it is
// discovered with a type assertion, like lsp.LanguageServerProvider, so the
// editor needs no change for another language:
//
//	if p, ok := mode.(lint.Provider); ok { ... }
//
// The editor (ge/lint.go) runs it when a file is opened and after it is
// saved, and shows the result with the diagnostics of the language server.
package lint

import (
	"context"
	"errors"
)

// Severity uses the LSP numbering, as editorleaf/diagnostic does.
type Severity int

const (
	Error       Severity = 1
	Warning     Severity = 2
	Information Severity = 3
	Hint        Severity = 4
)

// Diagnostic is one finding. Rows and columns are 0-based; columns are byte
// offsets in the row (ge's column), and the end is exclusive. A checker that
// only knows the line reports the whole row.
type Diagnostic struct {
	StartRow, StartCol int
	EndRow, EndCol     int
	Severity           Severity
	Message            string
	Source             string // the checker: "php -l"
}

// Provider is implemented by a language mode that has a checker.
type Provider interface {
	// LintName names the checker in messages ("php -l").
	LintName() string

	// Lint checks source, the text of the file path (rows joined with LF;
	// path is for the messages and the settings of the checker and may not
	// be on disk yet). It is called on a goroutine of its own and must stop
	// when ctx is done. No findings is an empty result and a nil error; an
	// error means the checker could not run (ErrNotInstalled when its
	// program is not on PATH).
	Lint(ctx context.Context, path string, source []byte) ([]Diagnostic, error)
}

// ErrNotInstalled is returned (wrapped) by Lint when the program of the
// checker is not found.
var ErrNotInstalled = errors.New("not installed")

// LineRange is the range of the text of row line (0-based) of source, without
// its indentation: what a checker that only knows the line number reports. A
// row past the end is taken as the last row. A blank row is a point at its
// start.
func LineRange(source []byte, line int) (startCol, endCol, row int) {
	row = 0
	start := 0
	for i := 0; i < len(source) && row < line; i++ {
		if source[i] == '\n' {
			row++
			start = i + 1
		}
	}
	end := start
	for end < len(source) && source[end] != '\n' {
		end++
	}
	if end > start && source[end-1] == '\r' {
		end--
	}
	indent := start
	for indent < end && (source[indent] == ' ' || source[indent] == '\t') {
		indent++
	}
	if indent == end {
		return 0, 0, row
	}
	return indent - start, end - start, row
}
