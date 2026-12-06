package mode

import (
	"errors"
	"fmt"
	"strings"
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
	cases := []struct {
		name    string
		found   bool
		version string
		err     error
		want    string
	}{
		{"no tsc", false, "", nil, "typescript-language-server --stdio"},
		{"TypeScript 6", true, "Version 6.0.3\n", nil, "typescript-language-server --stdio"},
		{"TypeScript 7", true, "Version 7.0.2\n", nil, "tsc --lsp --stdio"},
		{"tsc fails", true, "", errors.New("exit 1"), "typescript-language-server --stdio"},
	}
	for i, c := range cases {
		withTsc(t, fmt.Sprint(i), c.found, c.version, c.err)
		cfg := p.LSPServer()
		if got := strings.Join(append([]string{cfg.Command}, cfg.Args...), " "); got != c.want {
			t.Errorf("%s: LSPServer = %q, want %q", c.name, got, c.want)
		}
	}
}

// withTsc makes the tsc on PATH as given (key tells one installation from
// another) for the rest of the test.
func withTsc(t *testing.T, key string, found bool, version string, err error) {
	t.Helper()
	oldFile, oldVersion := tscFile, tscVersionOutput
	t.Cleanup(func() { tscFile, tscVersionOutput = oldFile, oldVersion })
	tscFile = func() (string, bool) { return "tsc" + key, found }
	tscVersionOutput = func() (string, error) { return version, err }
}

func TestTscProbeIsCached(t *testing.T) {
	runs := 0
	oldFile, oldVersion := tscFile, tscVersionOutput
	t.Cleanup(func() { tscFile, tscVersionOutput = oldFile, oldVersion })
	key := "a"
	tscFile = func() (string, bool) { return key, true }
	tscVersionOutput = func() (string, error) { runs++; return "Version 7.0.2", nil }

	tscIsNative()
	tscIsNative()
	if runs != 1 {
		t.Errorf("tsc --version ran %d times for one installation, want 1", runs)
	}
	key = "b" // installed again
	tscIsNative()
	if runs != 2 {
		t.Errorf("tsc --version ran %d times after installing again, want 2", runs)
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
