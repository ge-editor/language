package mode

import "github.com/ge-editor/gecore/lang"

// javaScriptTools are the npm packages of the language server, as the
// arguments of `npm install -g`. TypeScript 7 is the language server itself
// (tsc --lsp); typescript-language-server serves an older TypeScript (it
// needs the typescript package, tsserver, next to it). See javaScriptServer.
var javaScriptTools = []string{
	"typescript",
	"typescript-language-server",
}

// TerminalCommands implements lang.TerminalCommandProvider.
//
// javascript-install-tools runs `npm install -g typescript
// typescript-language-server` in the terminal, then waits for Enter so the
// result can be read.
func (jm *JavaScriptMode) TerminalCommands() []lang.TerminalCommand {
	args := append([]string{"install", "-g"}, javaScriptTools...)
	return []lang.TerminalCommand{{
		Name:        "javascript-install-tools",
		Description: "JavaScript: Install/Update Tools (typescript, typescript-language-server)",
		Steps: []lang.TerminalStep{
			{Program: "npm", Args: args},
		},
		PauseOnSuccess: true,
	}}
}
