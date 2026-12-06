package mode

import (
	"testing"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

func TestTypeScriptModes(t *testing.T) {
	ts, tsx := NewTypeScriptMode(), NewTSXMode()
	for path, want := range map[string]string{
		"a.ts":       "TypeScript",
		"/p/b.mts":   "TypeScript",
		"c.cts":      "TypeScript",
		"App.tsx":    "TSX",
		"UPPER.TS":   "TypeScript",
		"a.d.ts":     "TypeScript",
		"a.js":       "",
		"a.ts.bak":   "",
		"dir.ts/x":   "",
		"index.json": "",
	} {
		got := ""
		switch {
		case ts.HasMatchingExtension(path):
			got = ts.Name()
		case tsx.HasMatchingExtension(path):
			got = tsx.Name()
		}
		if got != want {
			t.Errorf("%q: mode %q, want %q", path, got, want)
		}
	}
	if NewJavaScriptMode().HasMatchingExtension("a.ts") {
		t.Error("JavaScriptMode takes .ts")
	}
}

func TestTypeScriptLanguageServer(t *testing.T) {
	for _, c := range []struct {
		m  lang.Mode
		id string
	}{{NewTypeScriptMode(), "typescript"}, {NewTSXMode(), "typescriptreact"}} {
		p, ok := c.m.(lsp.LanguageServerProvider)
		if !ok {
			t.Fatalf("%s does not implement lsp.LanguageServerProvider", c.m.Name())
		}
		if p.LSPLanguageID() != c.id {
			t.Errorf("%s: LSPLanguageID = %q, want %q", c.m.Name(), p.LSPLanguageID(), c.id)
		}
		withTsc(t, "7"+c.id, true, "Version 7.0.2", nil)
		if cfg := p.LSPServer(); cfg.Command != "tsc" {
			t.Errorf("%s: LSPServer = %+v, want tsc", c.m.Name(), cfg)
		}
	}
}

func TestTypeScriptInstallTools(t *testing.T) {
	cmds := NewTypeScriptMode().(lang.TerminalCommandProvider).TerminalCommands()
	if len(cmds) != 1 || cmds[0].Name != "typescript-install-tools" {
		t.Fatalf("commands = %+v", cmds)
	}
	// The JavaScript mode keeps its own name.
	js := NewJavaScriptMode().(lang.TerminalCommandProvider).TerminalCommands()
	if js[0].Name != "javascript-install-tools" {
		t.Errorf("javascript command renamed: %q", js[0].Name)
	}
}

func TestTypeScriptModesAreIndependent(t *testing.T) {
	a, b := NewTypeScriptMode(), NewTypeScriptMode()
	a.SetTabWidth(8)
	if b.GetTabWidth() == 8 {
		t.Error("two TypeScript modes share their settings")
	}
}
