package mode

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

// --------------------
// CSSMode implement gecore Mode interface
// --------------------

// CSSMode is the mode of CSS and of SCSS. The two share their tabs, their
// strings and the language server (vscode-css-language-server, which serves
// CSS, SCSS and Less), and differ in their name, extensions, languageId and
// comments (SCSS has // too):
//
//	NewCSSMode   .css   "CSS"   css
//	NewSCSSMode  .scss  "SCSS"  scss
//
// The name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/css.go. The indented
// syntax of Sass (.sass) is another grammar and has no mode.
type CSSMode struct {
	name       string
	languageID string
	exts       []string
	delimiters *lang.Delimiters
	comment    lang.CommentStyle
	tabWidth   int
	isSoftTab  bool
}

// NewCSSMode is the mode of .css files.
func NewCSSMode() lang.Mode {
	return &CSSMode{
		name:       "CSS",
		languageID: "css",
		exts:       []string{".css"},
		delimiters: cssDelimiters,
		comment:    lang.CommentStyle{Block: &lang.BlockDelimiter{Open: "/*", Close: "*/"}},
		tabWidth:   4,
		isSoftTab:  true,
	}
}

// NewSCSSMode is the mode of .scss files.
func NewSCSSMode() lang.Mode {
	return &CSSMode{
		name:       "SCSS",
		languageID: "scss",
		exts:       []string{".scss"},
		delimiters: scssDelimiters,
		comment:    lang.CommentStyle{Line: "//"},
		tabWidth:   4,
		isSoftTab:  true,
	}
}

func (cm *CSSMode) Name() string { return cm.name }

// LSPLanguageID and LSPServer implement lsp.LanguageServerProvider:
// vscode-css-language-server, of the npm package
// vscode-langservers-extracted (ESC x css-install-tools).
func (cm *CSSMode) LSPLanguageID() string { return cm.languageID }

func (cm *CSSMode) LSPServer() lsp.ServerConfig { return cssServer }

// provideFormatter: the server offers formatting (documentFormatting,
// ESC x lsp-format and the formatting on save) only when the client asks for
// it in initialize.
var cssServer = lsp.ServerConfig{
	Command: "vscode-css-language-server",
	Args:    []string{"--stdio"},

	InitializationOptions: map[string]any{"provideFormatter": true},
}

// cssTools are the npm packages of the language server, as the arguments of
// `npm install -g`.
var cssTools = []string{"vscode-langservers-extracted"}

// TerminalCommands implements lang.TerminalCommandProvider:
// css-install-tools (scss-install-tools in SCSS) runs `npm install -g
// vscode-langservers-extracted` in the terminal, then waits for Enter so the
// result can be read.
func (cm *CSSMode) TerminalCommands() []lang.TerminalCommand {
	name := strings.ToLower(cm.name)
	args := append([]string{"install", "-g"}, cssTools...)
	return []lang.TerminalCommand{{
		Name:        name + "-install-tools",
		Description: cm.name + ": Install/Update Tools (vscode-langservers-extracted)",
		Steps: []lang.TerminalStep{
			{Program: "npm", Args: args},
		},
		PauseOnSuccess: true,
	}}
}

// cssDelimiters: where the prose of a CSS file is, the comments and the
// strings (content: "..."). The values outside quotes (font names ...) are
// not prose to the delimiters.
var cssDelimiters = &lang.Delimiters{
	BlockComments: []lang.BlockDelimiter{{Open: "/*", Close: "*/"}},
	Strings: []lang.StringDelimiter{
		{Open: `"`, Close: `"`, Escape: '\\'},
		{Open: `'`, Close: `'`, Escape: '\\'},
	},
}

// scssDelimiters are those of CSS, and the // comments of SCSS. A // inside
// url(http://...) without quotes is taken for a comment by mistake.
var scssDelimiters = &lang.Delimiters{
	LineComments:  []string{"//"},
	BlockComments: cssDelimiters.BlockComments,
	Strings:       cssDelimiters.Strings,
}

// SpellDelimiters implements lang.SpellDelimiterProvider: the spell check
// looks at the comments and strings.
func (cm *CSSMode) SpellDelimiters() *lang.Delimiters { return cm.delimiters }

// CommentStyle implements lang.CommentStyleProvider: how a comment is
// written, for the comment-region command. /* */ in CSS (it has no line
// comment), // in SCSS.
func (cm *CSSMode) CommentStyle() lang.CommentStyle { return cm.comment }

// HasMatchingExtension checks if the given file path matches any of the
// extensions of the mode.
func (cm *CSSMode) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	for _, validExt := range cm.exts {
		if ext == validExt {
			return true
		}
	}
	return false
}

// Formatting: there is no formatter in the editor itself, so the source is
// returned as it is. The buffer is formatted by the language server before
// it is saved instead (FormatOnSaveWithLanguageServer).
func (cm *CSSMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

// IsFormattingBeforeSave: false, as the formatting before saving is not done
// by Formatting but by the language server (FormatOnSaveWithLanguageServer).
func (cm *CSSMode) IsFormattingBeforeSave() bool {
	return false
}

// FormatOnSaveWithLanguageServer implements lang.LanguageServerFormatter:
// vscode-css-language-server formats the buffer (as ESC x lsp-format does)
// before C-x C-s saves it. Without the server the buffer is saved as it is.
func (cm *CSSMode) FormatOnSaveWithLanguageServer() bool {
	return true
}

func (cm *CSSMode) GetDefaultTabWidth() int {
	return 2
}
func (cm *CSSMode) GetTabWidth() int {
	return cm.tabWidth
}
func (cm *CSSMode) SetTabWidth(tabWidth int) {
	cm.tabWidth = tabWidth
}

func (cm *CSSMode) GetDefaultSoftTab() bool {
	return true // Spaces, as Prettier does
}
func (cm *CSSMode) GetSoftTab() bool {
	return cm.isSoftTab
}
func (cm *CSSMode) SetSoftTab(isSoftTab bool) {
	cm.isSoftTab = isSoftTab
}

// RecommendedColumnWidth follows the default print width of Prettier.
func (cm *CSSMode) RecommendedColumnWidth() int {
	return 100
}

func (cm *CSSMode) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: as in the other modes without a formatter on save.
func (cm *CSSMode) ShowTrailingWhitespace() bool {
	return false
}
