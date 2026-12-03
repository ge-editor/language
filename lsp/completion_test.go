package lsp

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestCompletionOptions(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		chars   []string
		resolve bool
	}{
		{``, nil, false},
		{`true`, nil, false},
		{`{}`, nil, false},
		{`{"triggerCharacters":[".", "::", ""],"resolveProvider":true}`, []string{".", "::"}, true},
	} {
		caps := ServerCapabilities{CompletionProvider: json.RawMessage(tc.raw)}
		chars, resolve := caps.CompletionOptions()
		if !slices.Equal(chars, tc.chars) || resolve != tc.resolve {
			t.Errorf("%s: got %q %v, want %q %v", tc.raw, chars, resolve, tc.chars, tc.resolve)
		}
	}
}

// The items keep what the server sent (for completionItem/resolve) and
// their documentation, a string or MarkupContent, as plain text.
func TestParseCompletionDocumentation(t *testing.T) {
	raw := json.RawMessage(`{"isIncomplete":false,"items":[
		{"label":"Println","documentation":{"kind":"markdown","value":"Println formats.\n` + "```go\\nx\\n```" + `"}},
		{"label":"Print","documentation":"Print prints."},
		{"label":"x","data":{"id":7}}]}`)
	wire, err := parseCompletion(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != 3 {
		t.Fatalf("%d items", len(wire))
	}
	var back struct {
		Label string `json:"label"`
		Data  struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wire[2].raw, &back); err != nil || back.Label != "x" || back.Data.ID != 7 {
		t.Fatalf("raw item = %s (%v)", wire[2].raw, err)
	}

	doc := NewDocument("file:///a.go", "go", ServerCapabilities{}, 1, [][]byte{[]byte("fmt.")})
	items := convertCompletion(doc, Pos{Row: 0, Col: 4}, wire)
	got := map[string]string{}
	for _, it := range items {
		got[it.Label] = it.Documentation
		if len(it.raw) == 0 {
			t.Errorf("%s: no raw item", it.Label)
		}
	}
	want := map[string]string{"Println": "Println formats.\nx", "Print": "Print prints.", "x": ""}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: documentation %q, want %q", k, got[k], v)
		}
	}

	// An array result works the same.
	wire, err = parseCompletion(json.RawMessage(`[{"label":"a","documentation":"d"}]`))
	if err != nil || len(wire) != 1 || documentationText(wire[0].Documentation) != "d" || len(wire[0].raw) == 0 {
		t.Fatalf("array: %+v %v", wire, err)
	}
}

// A resolve of an item that cannot be resolved answers with what it has,
// without a server.
func TestResolveCompletionNotResolvable(t *testing.T) {
	var m Manager
	var got string
	m.ResolveCompletion(nil, CompletionItem{Documentation: "doc"}, func(doc string, err error) {
		if err != nil {
			t.Fatal(err)
		}
		got = doc
	})
	if got != "doc" {
		t.Fatalf("got %q", got)
	}
}
