//go:build cts

// go get github.com/tree-sitter/tree-sitter-typescript@latest

// This file implements editorleaf/syntax.Parser for TypeScript (.ts, .mts,
// .cts) and TSX (.tsx) with the grammars of
// github.com/tree-sitter/tree-sitter-typescript, which extend the grammar of
// JavaScript: the parser of javascript.go is used with them (the same walk,
// the template literals, colored by node type with theme.CodeColors; the
// node types of the types, such as type_identifier and predefined_type, are
// colored as they are in Go). It builds only with `-tags cts`.
package treesitter

import (
	ts "github.com/tree-sitter/go-tree-sitter"
	tsts "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"github.com/ge-editor/editorleaf/syntax"
)

func init() {
	// The names of language/mode.NewTypeScriptMode and NewTSXMode.
	syntax.Register("typescript", NewTypeScriptParser)
	syntax.Register("tsx", NewTSXParser)
}

// typeScriptScopes are the nodes of Sticky Scroll: those of JavaScript, and
// the declarations of TypeScript that have a body.
var typeScriptScopes = kindIn(
	"function_declaration",
	"generator_function_declaration",
	"class_declaration",
	"abstract_class_declaration",
	"method_definition",
	"interface_declaration",
	"enum_declaration",
	"internal_module", // namespace X { ... }
	"module",          // declare module "x" { ... }
)

// NewTypeScriptParser is a syntax.Factory for TypeScript.
func NewTypeScriptParser() syntax.Parser {
	return newJavaScriptFamilyParser(ts.NewLanguage(tsts.LanguageTypescript()), "typescript", typeScriptScopes)
}

// NewTSXParser is a syntax.Factory for TSX.
func NewTSXParser() syntax.Parser {
	return newJavaScriptFamilyParser(ts.NewLanguage(tsts.LanguageTSX()), "tsx", typeScriptScopes)
}
