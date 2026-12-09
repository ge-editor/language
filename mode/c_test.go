package mode

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

func TestCModeExtensions(t *testing.T) {
	c, cpp := NewCMode(), NewCppMode()
	for path, want := range map[string]string{ // the mode that takes path
		"main.c":         "C",
		"/p/MAIN.C":      "C++", // the C++ of old Unix compilers
		"pre.i":          "C",
		"a.cc":           "C++",
		"b.cpp":          "C++",
		"c.cxx":          "C++",
		"d.c++":          "C++",
		"e.hpp":          "C++",
		"f.hh":           "C++",
		"g.inl":          "C++",
		"m.cppm":         "C++",
		"main.go":        "",
		"c":              "",
		"dir.c/README":   "",
		"main.c.orig":    "",
		"Makefile":       "",
		"CMakeLists.txt": "",
	} {
		got := ""
		if c.HasMatchingExtension(path) {
			got = "C"
		}
		if cpp.HasMatchingExtension(path) {
			if got != "" {
				t.Errorf("%q matches both C and C++", path)
			}
			got = "C++"
		}
		if got != want {
			t.Errorf("mode of %q = %q, want %q", path, got, want)
		}
	}
}

func TestCModeHeader(t *testing.T) {
	c, cpp := NewCMode(), NewCppMode()
	for _, tc := range []struct {
		name  string
		files []string
		want  string
	}{
		{"C project", []string{"main.c", "util.c"}, "C"},
		{"C++ project", []string{"main.cpp"}, "C++"},
		{"both", []string{"main.c", "glue.cc"}, "C++"},
		{"old .C", []string{"main.C"}, "C++"},
		{"nothing else", nil, "C++"},
	} {
		dir := t.TempDir()
		for _, f := range append(tc.files, "x.h") {
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		h := filepath.Join(dir, "x.h")
		got := ""
		if c.HasMatchingExtension(h) {
			got = "C"
		}
		if cpp.HasMatchingExtension(h) {
			if got != "" {
				t.Errorf("%s: x.h matches both C and C++", tc.name)
			}
			got = "C++"
		}
		if got != tc.want {
			t.Errorf("%s: mode of x.h = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCModeLanguageServer(t *testing.T) {
	for _, tc := range []struct {
		m    lang.Mode
		name string
		id   string
	}{
		{NewCMode(), "C", "c"},
		{NewCppMode(), "C++", "cpp"},
	} {
		if tc.m.Name() != tc.name {
			t.Errorf("Name = %q, want %q", tc.m.Name(), tc.name)
		}
		p, ok := tc.m.(lsp.LanguageServerProvider)
		if !ok {
			t.Fatalf("%s does not implement lsp.LanguageServerProvider", tc.name)
		}
		if p.LSPLanguageID() != tc.id {
			t.Errorf("%s: LSPLanguageID = %q, want %q", tc.name, p.LSPLanguageID(), tc.id)
		}
		if cfg := p.LSPServer(); cfg.Command != "clangd" {
			t.Errorf("%s: LSPServer = %+v", tc.name, cfg)
		}
	}
	// One clangd for both languages: the same command and arguments.
	a := NewCMode().(lsp.LanguageServerProvider).LSPServer()
	b := NewCppMode().(lsp.LanguageServerProvider).LSPServer()
	if strings.Join(append([]string{a.Command}, a.Args...), " ") != strings.Join(append([]string{b.Command}, b.Args...), " ") {
		t.Errorf("C and C++ start different servers: %+v %+v", a, b)
	}
}

func TestCModeDelimitersAndComment(t *testing.T) {
	m := NewCMode()
	if lang.SpellDelimitersOf(m) == nil {
		t.Fatal("no spell delimiters")
	}
	st, ok := lang.CommentStyleOf(m)
	if !ok || st.Line != "//" {
		t.Errorf("CommentStyle = %+v, %v", st, ok)
	}
}

func TestCModeFormattingFile(t *testing.T) {
	m := NewCMode()
	if !m.IsFormattingBeforeSave() {
		t.Error("IsFormattingBeforeSave = false")
	}
	ff, ok := m.(lang.FileFormatter)
	if !ok {
		t.Fatal("CMode does not implement lang.FileFormatter")
	}

	src := []byte("int  main(){return 0;}\n")
	if out, err := m.Formatting(src); err != nil || string(out) != string(src) {
		t.Errorf("Formatting without a path changed the source: %q, %v", out, err)
	}

	// The path is made absolute before clang-format sees it.
	var gotPath string
	saved := clangFormat
	t.Cleanup(func() { clangFormat = saved })
	clangFormat = func(path string, source []byte) ([]byte, error) {
		gotPath = path
		return []byte("formatted\n"), nil
	}
	if out, err := ff.FormattingFile("rel/a.c", src); err != nil || string(out) != "formatted\n" {
		t.Errorf("FormattingFile = %q, %v", out, err)
	}
	if !filepath.IsAbs(gotPath) {
		t.Errorf("clang-format got %q, want an absolute path", gotPath)
	}

	// An error is returned as it is: the buffer is saved unformatted.
	clangFormat = func(string, []byte) ([]byte, error) { return nil, errors.New("no clang-format") }
	if _, err := ff.FormattingFile("/p/a.c", src); err == nil {
		t.Error("the error of clang-format was lost")
	}
}

// TestClangFormat runs the real clang-format, when there is one: a project
// with a .clang-format is formatted, one without is left as it is.
func TestClangFormat(t *testing.T) {
	if _, err := exec.LookPath("clang-format"); err != nil {
		t.Skip("clang-format is not installed")
	}
	src := []byte("int  main(){return 0;}\n")

	plain := t.TempDir()
	out, err := clangFormat(filepath.Join(plain, "a.c"), src)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(src) {
		t.Errorf("without .clang-format: %q, want it unchanged", out)
	}

	styled := t.TempDir()
	if err := os.WriteFile(filepath.Join(styled, ".clang-format"), []byte("BasedOnStyle: LLVM\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(styled, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = clangFormat(filepath.Join(styled, "src", "a.c"), src)
	if err != nil {
		t.Fatal(err)
	}
	if want := "int main() { return 0; }\n"; string(out) != want {
		t.Errorf("with .clang-format: %q, want %q", out, want)
	}
}
