//go:build cts

package treesitter

import (
	"testing"

	"github.com/ge-editor/editorleaf/syntax"
)

func TestPHPRegistered(t *testing.T) {
	if _, ok := syntax.Lookup("PHP"); !ok {
		t.Fatal("no parser is registered for PHP")
	}
}

func TestPHPSpans(t *testing.T) {
	src := "<?php\n" + // 0
		"function f(int $a): string { // c\n" + // 1
		"    return \"x $a y\" . 'z';\n" + // 2
		"}\n"
	spans, _ := cSpans(t, NewPHPParser, src)
	checkCColors(t, spans, []cColorCase{
		{"<?php", 0, 0, "php.php_tag"},
		{"function", 1, 0, "php.function"},
		{"f", 1, 9, ""},
		{"int", 1, 11, "php.primitive_type"},
		{"$a", 1, 15, "php.variable_name"},
		{"comment", 1, 30, "php.comment"},
		{"return", 2, 4, "php.return"},
		{"\"x ", 2, 11, "php.string"},
		{"$a in the string", 2, 14, "php.variable_name"},
		{"y\" after the variable", 2, 17, "php.string"},
		{"'z'", 2, 22, "php.string"},
	})
}

func TestPHPOutline(t *testing.T) {
	src := "<?php\n" + // 0
		"namespace App;\n" + // 1: no block, not a scope
		"class A {\n" + // 2
		"    public function f() {\n" + // 3
		"    }\n" + // 4
		"}\n" // 5
	_, scopes := cSpans(t, NewPHPParser, src)
	want := []syntax.Scope{{HeaderRow: 2, EndRow: 5}, {HeaderRow: 3, EndRow: 4}}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Errorf("scopes[%d] = %v, want %v", i, scopes[i], want[i])
		}
	}
}
