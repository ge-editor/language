package mode

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

// --------------------
// JavaScriptMode implement gecore Mode interface
// --------------------

// NewJavaScriptMode is the mode of .js, .mjs, .cjs and .jsx files (JSX is
// part of the same grammar and the same language server).
func NewJavaScriptMode() lang.Mode {
	return &JavaScriptMode{
		exts:      []string{".js", ".mjs", ".cjs", ".jsx"},
		tabWidth:  2,
		isSoftTab: true,
	}
}

type JavaScriptMode struct {
	exts      []string
	tabWidth  int
	isSoftTab bool
}

// Name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/javascript.go.
func (jm *JavaScriptMode) Name() string {
	return "JavaScript"
}

// LSPLanguageID and LSPServer implement lsp.LanguageServerProvider.
//
// TypeScript 7 (the native port) is a language server itself: `tsc --lsp
// --stdio`. With an older TypeScript, typescript-language-server serves
// JavaScript (it is a front end of tsserver, which TypeScript 7 no longer
// has). Which one is decided by the version of the tsc on PATH (see
// javaScriptServer); install them with ESC x javascript-install-tools.
func (jm *JavaScriptMode) LSPLanguageID() string { return "javascript" }

func (jm *JavaScriptMode) LSPServer() lsp.ServerConfig {
	return javaScriptServer()
}

// javaScriptDelimiters: where the prose of a JavaScript file is. A template
// literal is a string (the code of its ${...} is checked as prose too: the
// delimiters cannot tell). A regular expression literal is not known to them,
// so a quote inside one can start a string by mistake.
var javaScriptDelimiters = &lang.Delimiters{
	LineComments:  []string{"//"},
	BlockComments: []lang.BlockDelimiter{{Open: "/*", Close: "*/"}},
	Strings: []lang.StringDelimiter{
		{Open: `"`, Close: `"`, Escape: '\\'},
		{Open: `'`, Close: `'`, Escape: '\\'},
		{Open: "`", Close: "`", Escape: '\\', Multiline: true},
	},
}

// SpellDelimiters implements lang.SpellDelimiterProvider: the spell check
// looks at the comments and strings.
func (jm *JavaScriptMode) SpellDelimiters() *lang.Delimiters { return javaScriptDelimiters }

// HasMatchingExtension checks if the given file path matches any of the extensions in JavaScriptMode.exts
func (jm *JavaScriptMode) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath)) // Get the file extension in lowercase
	for _, validExt := range jm.exts {
		if ext == strings.ToLower(validExt) {
			return true
		}
	}
	return false
}

// Formatting: there is no formatter in the editor itself, so the source is
// returned as it is and the buffer is not formatted before saving. The
// language server formats on request (ESC x lsp-format).
func (jm *JavaScriptMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

func (jm *JavaScriptMode) IsFormattingBeforeSave() bool {
	return false
}

func (jm *JavaScriptMode) GetDefaultTabWidth() int {
	return 2
}
func (jm *JavaScriptMode) GetTabWidth() int {
	return jm.tabWidth
}
func (jm *JavaScriptMode) SetTabWidth(tabWidth int) {
	jm.tabWidth = tabWidth
}

func (jm *JavaScriptMode) GetDefaultSoftTab() bool {
	return true // Spaces, as Prettier and most JavaScript projects do
}
func (jm *JavaScriptMode) GetSoftTab() bool {
	return jm.isSoftTab
}
func (jm *JavaScriptMode) SetSoftTab(isSoftTab bool) {
	jm.isSoftTab = isSoftTab
}

// RecommendedColumnWidth returns the recommended column width.
// It follows the default print width of Prettier.
func (jm *JavaScriptMode) RecommendedColumnWidth() int {
	return 100
}

func (jm *JavaScriptMode) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: nothing removes trailing whitespace on save, so it
// is shown.
func (jm *JavaScriptMode) ShowTrailingWhitespace() bool {
	return false
}
