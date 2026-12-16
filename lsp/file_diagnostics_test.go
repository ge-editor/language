package lsp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConvertFileDiagnostics(t *testing.T) {
	lines := [][]byte{[]byte("package a"), []byte("var s = \"あ\" + x")}
	list := []wireDiagnostic{{
		// x is at UTF-16 character 14, byte column 16.
		Range:    Range{Start: Position{Line: 1, Character: 14}, End: Position{Line: 1, Character: 15}},
		Severity: 1,
		Code:     []byte(`"UndeclaredName"`),
		Source:   "compiler",
		Message:  "undefined: x",
	}, {
		Range:   Range{Start: Position{Line: 9, Character: 3}, End: Position{Line: 9, Character: 4}},
		Message: "beyond the file",
	}}

	got := convertFileDiagnostics(list, lines, PositionEncodingUTF16)
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	d := got[0]
	if d.Start != (Pos{Row: 1, Col: 16}) || d.End != (Pos{Row: 1, Col: 17}) {
		t.Errorf("range = %v-%v", d.Start, d.End)
	}
	if d.Severity != SeverityError || d.Code != "UndeclaredName" || d.Source != "compiler" {
		t.Errorf("fields = %+v", d)
	}
	if d.Text != "var s = \"あ\" + x" {
		t.Errorf("Text = %q", d.Text)
	}
	if e := got[1]; e.Start != (Pos{Row: 9, Col: 3}) || e.Text != "" || e.Severity != SeverityError {
		t.Errorf("beyond = %+v", e)
	}
}

func TestFileDiagnosticsOfFileNotOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "b.go")
	if err := os.WriteFile(path, []byte("package a\r\nfunc f() { y }\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	type call struct {
		path  string
		items []FileDiagnostic
	}
	var calls []call
	m, err := NewManager(ManagerOptions{
		Servers:  func(string) (ServerConfig, bool) { return ServerConfig{}, false },
		Dispatch: func(f func()) { f() },
		OnFileDiagnostics: func(p string, items []FileDiagnostic) {
			calls = append(calls, call{p, items})
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	uri := FileURI(path)
	m.fileDiagnostics(nil, &publishDiagnosticsParams{URI: uri, Diagnostics: []wireDiagnostic{{
		Range:    Range{Start: Position{Line: 1, Character: 11}, End: Position{Line: 1, Character: 12}},
		Severity: 1,
		Message:  "undefined: y",
	}}})
	if len(calls) != 1 || calls[0].path != path || len(calls[0].items) != 1 {
		t.Fatalf("calls = %+v", calls)
	}
	if it := calls[0].items[0]; it.Start != (Pos{Row: 1, Col: 11}) || it.Text != "func f() { y }" {
		t.Errorf("item = %+v", it)
	}

	// An empty list clears a file that had diagnostics, once.
	m.fileDiagnostics(nil, &publishDiagnosticsParams{URI: uri})
	m.fileDiagnostics(nil, &publishDiagnosticsParams{URI: uri})
	if len(calls) != 2 || calls[1].items != nil {
		t.Fatalf("after clear: calls = %+v", calls)
	}

	// The Manager going away clears what is left.
	m.fileDiagnostics(nil, &publishDiagnosticsParams{URI: uri, Diagnostics: []wireDiagnostic{{Message: "x"}}})
	m.forgetFileDiagnostics("")
	if len(calls) != 4 || calls[3].path != path || calls[3].items != nil {
		t.Fatalf("after forget: calls = %+v", calls)
	}
}
