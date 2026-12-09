package mode

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ge-editor/language/lint"
)

// The syntax check of PHP: `php -l` reads the text of the buffer on stdin
// (so an unsaved buffer can be checked too) and prints
//
//	Parse error: syntax error, unexpected token ";" in Standard input code on line 2
//	Errors parsing Standard input code
//
// The settings make the output the same on every installation: the errors
// go to stdout, once (not to the log on stderr too), as plain text. A
// compile error (Fatal error: Cannot redeclare f()) and a deprecation are
// reported the same way; they get the severity of their kind.

// LintName and Lint implement lint.Provider.
func (pm *PHPMode) LintName() string { return "php -l" }

func (pm *PHPMode) Lint(ctx context.Context, path string, source []byte) ([]lint.Diagnostic, error) {
	out, err := phpLintOutput(ctx, path, source)
	if err != nil {
		return nil, err
	}
	return parsePHPLint(out, source), nil
}

var phpLintArgs = []string{
	"-d", "display_errors=stdout",
	"-d", "log_errors=0",
	"-d", "html_errors=0",
	"-d", "error_reporting=-1",
	"-l",
}

// phpLintOutput runs `php -l` on source and returns its stdout. php exits
// with 255 when the code has errors: that is a result, not a failure. A
// variable for the tests.
var phpLintOutput = func(ctx context.Context, path string, source []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "php", phpLintArgs...)
	if path != "" {
		cmd.Dir = filepath.Dir(path) // for a .user.ini or the like
	}
	cmd.Stdin = bytes.NewReader(source)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, fmt.Errorf("php: %w", lint.ErrNotInstalled)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil, fmt.Errorf("php -l: %w", err)
	}
	if err != nil && stdout.Len() == 0 {
		// It failed without a report: php itself is broken (a bad
		// php.ini, a missing extension ...).
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("php -l: %s", msg)
	}
	return stdout.Bytes(), nil
}

// phpLintLine is one report of php: its kind, the message and the line.
// "PHP " is in front when it comes from the log instead of the display.
var phpLintLine = regexp.MustCompile(`(?m)^(?:PHP )?([A-Za-z ]+?): +(.*) in Standard input code on line (\d+)\s*$`)

// parsePHPLint turns the output of `php -l` into diagnostics on the rows of
// source.
func parsePHPLint(out, source []byte) []lint.Diagnostic {
	var diags []lint.Diagnostic
	seen := map[string]bool{}
	for _, m := range phpLintLine.FindAllSubmatch(out, -1) {
		kind, msg := string(m[1]), string(m[2])
		line, err := strconv.Atoi(string(m[3]))
		if err != nil || line < 1 {
			continue
		}
		key := kind + "\x00" + msg + "\x00" + string(m[3])
		if seen[key] {
			continue // the same report from the display and the log
		}
		seen[key] = true

		start, end, row := lint.LineRange(source, line-1)
		diags = append(diags, lint.Diagnostic{
			StartRow: row, StartCol: start,
			EndRow: row, EndCol: end,
			Severity: phpLintSeverity(kind),
			Message:  kind + ": " + msg,
			Source:   "php -l",
		})
	}
	return diags
}

// phpLintSeverity is the severity of a kind of report of php.
func phpLintSeverity(kind string) lint.Severity {
	k := strings.ToLower(kind)
	switch {
	case strings.Contains(k, "error"):
		return lint.Error // Parse error, Fatal error, Compile error
	case strings.Contains(k, "warning"), strings.Contains(k, "deprecated"):
		return lint.Warning
	default:
		return lint.Information // Notice, Strict Standards
	}
}
