package mode

import (
	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

// --------------------
// TypeScriptMode implement gecore Mode interface
// --------------------

// TypeScriptMode is the mode of TypeScript. It is JavaScriptMode with its own
// name, extensions and languageId: the same tabs, comments, strings (the
// delimiters of the prose) and language server (TypeScript 7's tsc --lsp, or
// typescript-language-server; see javaScriptServer), which serves both
// languages from one process per project.
//
// There are two of them, because TSX is a grammar of its own (JSX inside
// TypeScript) and the language server takes it as its own languageId:
//
//	NewTypeScriptMode  .ts .mts .cts  "TypeScript"  typescript
//	NewTSXMode         .tsx           "TSX"         typescriptreact
//
// The name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/typescript.go.
type TypeScriptMode struct {
	*JavaScriptMode
	name       string
	languageID string
}

// NewTypeScriptMode is the mode of .ts, .mts and .cts files.
func NewTypeScriptMode() lang.Mode {
	return newTypeScriptMode("TypeScript", "typescript", ".ts", ".mts", ".cts")
}

// NewTSXMode is the mode of .tsx files.
func NewTSXMode() lang.Mode {
	return newTypeScriptMode("TSX", "typescriptreact", ".tsx")
}

func newTypeScriptMode(name, languageID string, exts ...string) *TypeScriptMode {
	js := NewJavaScriptMode().(*JavaScriptMode)
	js.exts = exts
	return &TypeScriptMode{JavaScriptMode: js, name: name, languageID: languageID}
}

func (tm *TypeScriptMode) Name() string { return tm.name }

// LSPLanguageID and LSPServer implement lsp.LanguageServerProvider.
func (tm *TypeScriptMode) LSPLanguageID() string { return tm.languageID }

func (tm *TypeScriptMode) LSPServer() lsp.ServerConfig { return javaScriptServer() }

// TerminalCommands implements lang.TerminalCommandProvider: the same npm
// packages as javascript-install-tools, under the name of the language.
func (tm *TypeScriptMode) TerminalCommands() []lang.TerminalCommand {
	cmds := tm.JavaScriptMode.TerminalCommands()
	for i := range cmds {
		cmds[i].Name = "typescript-install-tools"
		cmds[i].Description = "TypeScript: Install/Update Tools (typescript, typescript-language-server)"
	}
	return cmds
}
