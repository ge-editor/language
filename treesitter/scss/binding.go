//go:build cts

// Package scss is the tree-sitter grammar of SCSS, vendored from
// github.com/tree-sitter-grammars/tree-sitter-scss v1.0.0 (MIT, see
// LICENSE): src/parser.c, src/scanner.c and src/tree_sitter/*.h, as they are.
//
// It is vendored because the grammar cannot be fetched with go get: in
// v1.0.0, bindings/go/go.mod names the module
// github.com/tree-sitter-grammars/tree-sitter-scss although it is in
// bindings/go (and requires smacker/go-tree-sitter), and the later commits
// removed the Go binding. The grammar itself has not changed since v1.0.0
// (only the parser was generated again with a newer tree-sitter).
//
// parser.c is of ABI 14, which go-tree-sitter v0.25.0 reads. To update it,
// copy the files of a newer tag here and run the tests of
// language/treesitter (scss_test.go).
//
// Like the rest of language/treesitter it builds only with `-tags cts`.
package scss

// #cgo CFLAGS: -std=c11 -fPIC
// #include "tree_sitter/parser.h"
// const TSLanguage *tree_sitter_scss(void);
import "C"

import "unsafe"

// Language is the tree-sitter Language of SCSS, for
// go-tree-sitter's NewLanguage.
func Language() unsafe.Pointer {
	return unsafe.Pointer(C.tree_sitter_scss())
}
