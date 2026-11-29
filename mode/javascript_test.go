package mode

import (
	"testing"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

func TestJavaScriptModeExtensions(t *testing.T) {
	m := NewJavaScriptMode()
	for path, want := range map[string]bool{
		"a.js":            true,
		"/p/b.mjs":        true,
		"c.cjs":           true,
		"App.jsx":         true,
		"UPPER.JS":        true,
		"data.json":       false,
		"a.ts":            false,
		"main.go":         false,
		"js":              false,
		"dir.js/README":   false,
		"a.js.bak":        false,
		"/p/.eslintrc.js": true,
	} {
		if got := m.HasMatchingExtension(path); got != want {
			t.Errorf("HasMatchingExtension(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestJavaScriptModeLanguageServer(t *testing.T) {
	p, ok := NewJavaScriptMode().(lsp.LanguageServerProvider)
	if !ok {
		t.Fatal("JavaScriptMode does not implement lsp.LanguageServerProvider")
	}
	if p.LSPLanguageID() != "javascript" {
		t.Errorf("LSPLanguageID = %q", p.LSPLanguageID())
	}
	cfg := p.LSPServer()
	if cfg.Command != "typescript-language-server" || len(cfg.Args) != 1 || cfg.Args[0] != "--stdio" {
		t.Errorf("LSPServer = %+v", cfg)
	}
}

func TestJavaScriptModeOffersInstallTools(t *testing.T) {
	provider, ok := NewJavaScriptMode().(lang.TerminalCommandProvider)
	if !ok {
		t.Fatal("JavaScriptMode does not implement lang.TerminalCommandProvider")
	}
	cmds := provider.TerminalCommands()
	if len(cmds) != 1 || cmds[0].Name != "javascript-install-tools" {
		t.Fatalf("commands = %+v", cmds)
	}
	steps := cmds[0].Steps
	if len(steps) != 1 || steps[0].Program != "npm" {
		t.Fatalf("steps = %+v", steps)
	}
	want := []string{"install", "-g", "typescript", "typescript-language-server"}
	if len(steps[0].Args) != len(want) {
		t.Fatalf("args = %v, want %v", steps[0].Args, want)
	}
	for i := range want {
		if steps[0].Args[i] != want[i] {
			t.Fatalf("args = %v, want %v", steps[0].Args, want)
		}
	}
}

func TestJavaScriptModeCommentStyleAndDelimiters(t *testing.T) {
	m := NewJavaScriptMode()
	st, ok := lang.CommentStyleOf(m)
	if !ok || st.Line != "//" {
		t.Errorf("CommentStyleOf = %+v, %v; want a // line comment", st, ok)
	}
	d := lang.SpellDelimitersOf(m)
	if d == nil || len(d.Strings) != 3 {
		t.Fatalf("SpellDelimiters = %+v", d)
	}
}

func TestJavaScriptModeSettings(t *testing.T) {
	m := NewJavaScriptMode()
	if m.Name() != "JavaScript" {
		t.Errorf("Name = %q", m.Name())
	}
	if m.GetTabWidth() != 2 || !m.GetSoftTab() || m.IsFormattingBeforeSave() {
		t.Errorf("tab=%d soft=%v formatBeforeSave=%v", m.GetTabWidth(), m.GetSoftTab(), m.IsFormattingBeforeSave())
	}
	src := []byte("const a = 1\n")
	if out, err := m.Formatting(src); err != nil || string(out) != string(src) {
		t.Errorf("Formatting changed the source: %q, %v", out, err)
	}
}
