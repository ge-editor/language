package mode

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lint"
	"github.com/ge-editor/language/lsp"
)

func TestPHPModeExtensions(t *testing.T) {
	m := NewPHPMode()
	for path, want := range map[string]bool{
		"index.php":      true,
		"/p/view.phtml":  true,
		"OLD.PHP5":       true,
		"a.phps":         true,
		"composer.json":  false,
		"php":            false,
		"dir.php/README": false,
		"a.php.bak":      false,
		"main.go":        false,
	} {
		if got := m.HasMatchingExtension(path); got != want {
			t.Errorf("HasMatchingExtension(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestPHPModeLanguageServer(t *testing.T) {
	m := NewPHPMode()
	if m.Name() != "PHP" {
		t.Errorf("Name = %q", m.Name())
	}
	p, ok := m.(lsp.LanguageServerProvider)
	if !ok {
		t.Fatal("PHPMode does not implement lsp.LanguageServerProvider")
	}
	if p.LSPLanguageID() != "php" {
		t.Errorf("LSPLanguageID = %q", p.LSPLanguageID())
	}
	cfg := p.LSPServer()
	if cfg.Command != "phpactor" || len(cfg.Args) != 1 || cfg.Args[0] != "language-server" {
		t.Errorf("LSPServer = %+v", cfg)
	}
}

func TestPHPModeEditing(t *testing.T) {
	m := NewPHPMode()
	if m.GetTabWidth() != 4 || !m.GetSoftTab() || m.IsFormattingBeforeSave() {
		t.Errorf("tab=%d soft=%v formatBeforeSave=%v", m.GetTabWidth(), m.GetSoftTab(), m.IsFormattingBeforeSave())
	}
	if st, ok := lang.CommentStyleOf(m); !ok || st.Line != "//" {
		t.Errorf("CommentStyle = %+v, %v", st, ok)
	}
	if lang.SpellDelimitersOf(m) == nil {
		t.Error("no spell delimiters")
	}
	if _, ok := m.(lint.Provider); !ok {
		t.Error("PHPMode does not implement lint.Provider")
	}
}

func TestParsePHPLint(t *testing.T) {
	src := []byte("<?php\n    $a = ;\nfunction f() {}\nfunction f() {}\n")
	out := []byte("\n" +
		"Parse error: syntax error, unexpected token \";\" in Standard input code on line 2\n" +
		"PHP Parse error:  syntax error, unexpected token \";\" in Standard input code on line 2\n" +
		"Fatal error: Cannot redeclare f() (previously declared in Standard input code:3) in Standard input code on line 4\n" +
		"Deprecated: Something old in Standard input code on line 1\n" +
		"Errors parsing Standard input code\n")
	got := parsePHPLint(out, src)
	want := []lint.Diagnostic{
		{StartRow: 1, StartCol: 4, EndRow: 1, EndCol: 10, Severity: lint.Error,
			Message: "Parse error: syntax error, unexpected token \";\"", Source: "php -l"},
		{StartRow: 3, StartCol: 0, EndRow: 3, EndCol: 15, Severity: lint.Error,
			Message: "Fatal error: Cannot redeclare f() (previously declared in Standard input code:3)", Source: "php -l"},
		{StartRow: 0, StartCol: 0, EndRow: 0, EndCol: 5, Severity: lint.Warning,
			Message: "Deprecated: Something old", Source: "php -l"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d diagnostics: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v\nwant %+v", i, got[i], want[i])
		}
	}

	if d := parsePHPLint([]byte("No syntax errors detected in Standard input code\n"), src); len(d) != 0 {
		t.Errorf("a clean file: %+v", d)
	}
}

func TestPHPLintNotInstalled(t *testing.T) {
	saved := phpLintOutput
	t.Cleanup(func() { phpLintOutput = saved })
	phpLintOutput = func(context.Context, string, []byte) ([]byte, error) {
		return nil, lint.ErrNotInstalled
	}
	if _, err := NewPHPMode().(lint.Provider).Lint(context.Background(), "a.php", nil); !errors.Is(err, lint.ErrNotInstalled) {
		t.Errorf("err = %v", err)
	}
}

// TestPHPLintReal runs the real php, when there is one.
func TestPHPLintReal(t *testing.T) {
	if _, err := exec.LookPath("php"); err != nil {
		t.Skip("php is not installed")
	}
	p := NewPHPMode().(lint.Provider)
	ctx := context.Background()

	d, err := p.Lint(ctx, "", []byte("<?php\n$a = 1;\n"))
	if err != nil || len(d) != 0 {
		t.Errorf("a clean file: %+v, %v", d, err)
	}

	d, err = p.Lint(ctx, "", []byte("<?php\n$a = ;\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != 1 || d[0].StartRow != 1 || d[0].Severity != lint.Error {
		t.Errorf("a syntax error: %+v", d)
	}
}
