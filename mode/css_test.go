package mode

import (
	"testing"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

func TestCSSModes(t *testing.T) {
	css, scss := NewCSSMode(), NewSCSSMode()
	for path, want := range map[string]string{
		"a.css":      "CSS",
		"/p/B.CSS":   "CSS",
		"a.scss":     "SCSS",
		"_part.scss": "SCSS",
		"a.sass":     "",
		"a.less":     "",
		"a.css.map":  "",
		"dir.css/x":  "",
	} {
		got := ""
		switch {
		case css.HasMatchingExtension(path):
			got = css.Name()
		case scss.HasMatchingExtension(path):
			got = scss.Name()
		}
		if got != want {
			t.Errorf("%q: mode %q, want %q", path, got, want)
		}
	}
}

func TestCSSModesComments(t *testing.T) {
	cs := NewCSSMode().(lang.CommentStyleProvider).CommentStyle()
	if cs.Block == nil || cs.Block.Open != "/*" || cs.Line != "" {
		t.Errorf("CSS comment style = %+v", cs)
	}
	ss := NewSCSSMode().(lang.CommentStyleProvider).CommentStyle()
	if ss.Line != "//" {
		t.Errorf("SCSS comment style = %+v", ss)
	}
	if d := NewCSSMode().(lang.SpellDelimiterProvider).SpellDelimiters(); len(d.LineComments) != 0 {
		t.Errorf("CSS has line comments: %v", d.LineComments)
	}
	if d := NewSCSSMode().(lang.SpellDelimiterProvider).SpellDelimiters(); len(d.LineComments) != 1 {
		t.Errorf("SCSS line comments: %v", d.LineComments)
	}
}

func TestCSSLanguageServer(t *testing.T) {
	for _, c := range []struct {
		m  lang.Mode
		id string
	}{{NewCSSMode(), "css"}, {NewSCSSMode(), "scss"}} {
		p, ok := c.m.(lsp.LanguageServerProvider)
		if !ok {
			t.Fatalf("%s does not implement lsp.LanguageServerProvider", c.m.Name())
		}
		if p.LSPLanguageID() != c.id {
			t.Errorf("%s: LSPLanguageID = %q, want %q", c.m.Name(), p.LSPLanguageID(), c.id)
		}
		cfg := p.LSPServer()
		if cfg.Command != "vscode-css-language-server" {
			t.Errorf("%s: LSPServer = %+v", c.m.Name(), cfg)
		}
		// Without it the server does not format (ESC x lsp-format, on save).
		if o, _ := cfg.InitializationOptions.(map[string]any); o["provideFormatter"] != true {
			t.Errorf("%s: InitializationOptions = %v, want provideFormatter", c.m.Name(), cfg.InitializationOptions)
		}
	}
	cmds := NewSCSSMode().(lang.TerminalCommandProvider).TerminalCommands()
	if len(cmds) != 1 || cmds[0].Name != "scss-install-tools" {
		t.Errorf("SCSS commands = %+v", cmds)
	}
}

func TestCSSFormatOnSave(t *testing.T) {
	for _, m := range []lang.Mode{NewCSSMode(), NewSCSSMode()} {
		f, ok := m.(lang.LanguageServerFormatter)
		if !ok || !f.FormatOnSaveWithLanguageServer() {
			t.Errorf("%s is not formatted by the language server on save", m.Name())
		}
		// Not by Formatting: EditBuffer.Save must not wait for it.
		if m.IsFormattingBeforeSave() {
			t.Errorf("%s: IsFormattingBeforeSave", m.Name())
		}
	}
}

func TestCSSModesAreIndependent(t *testing.T) {
	a, b := NewCSSMode(), NewCSSMode()
	a.SetTabWidth(8)
	if b.GetTabWidth() == 8 {
		t.Error("two CSS modes share their settings")
	}
}
