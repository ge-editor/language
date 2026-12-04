package mode

import (
	"testing"

	"github.com/ge-editor/gecore/lang"
)

func TestHTMLModeExtensions(t *testing.T) {
	m := NewHTMLMode()
	for path, want := range map[string]bool{
		"index.html":   true,
		"/p/a.htm":     true,
		"UPPER.HTML":   true,
		"b.xhtml":      true,
		"a.html.bak":   false,
		"style.css":    false,
		"html":         false,
		"dir.html/a.c": false,
	} {
		if got := m.HasMatchingExtension(path); got != want {
			t.Errorf("HasMatchingExtension(%q) = %v, want %v", path, got, want)
		}
	}
	if m.Name() != "HTML" {
		t.Errorf("Name = %q", m.Name())
	}
	if _, ok := m.(lang.CommentStyleProvider); !ok {
		t.Error("no comment style")
	}
}
