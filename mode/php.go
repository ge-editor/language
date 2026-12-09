package mode

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

// --------------------
// PHPMode implement gecore Mode interface
// --------------------

// NewPHPMode is the mode of PHP files. The syntax is colored by the
// tree-sitter grammar of PHP (language/treesitter/php.go, with `-tags cts`),
// the language server is Phpactor, and `php -l` checks the syntax (see
// php_lint.go).
func NewPHPMode() lang.Mode {
	return &PHPMode{
		exts:      []string{".php", ".phtml", ".php3", ".php4", ".php5", ".php7", ".php8", ".phps"},
		tabWidth:  4,
		isSoftTab: true,
	}
}

type PHPMode struct {
	exts      []string
	tabWidth  int
	isSoftTab bool
}

// Name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/php.go.
func (pm *PHPMode) Name() string {
	return "PHP"
}

// LSPLanguageID and LSPServer implement lsp.LanguageServerProvider: Phpactor
// (`phpactor language-server`). Its settings are read from .phpactor.json
// (or .phpactor.yml) of the project; a composer.json marks the root of a
// project (see lspProjectMarkers of ge).
func (pm *PHPMode) LSPLanguageID() string { return "php" }

func (pm *PHPMode) LSPServer() lsp.ServerConfig { return phpactorServer }

var phpactorServer = lsp.ServerConfig{
	Command: "phpactor",
	Args:    []string{"language-server"},
}

// phpDelimiters: where the prose of a PHP file is. # is a comment too (but
// #[...] is an attribute of PHP 8, which the delimiters take as a comment).
// A heredoc or nowdoc is not known to them.
var phpDelimiters = &lang.Delimiters{
	LineComments:  []string{"//", "#"},
	BlockComments: []lang.BlockDelimiter{{Open: "/*", Close: "*/"}},
	Strings: []lang.StringDelimiter{
		{Open: `"`, Close: `"`, Escape: '\\', Multiline: true},
		{Open: `'`, Close: `'`, Escape: '\\', Multiline: true},
	},
}

// SpellDelimiters implements lang.SpellDelimiterProvider: the spell check
// looks at the comments and strings.
func (pm *PHPMode) SpellDelimiters() *lang.Delimiters { return phpDelimiters }

// CommentStyle implements lang.CommentStyleProvider: comment-region writes
// // (said here, so that it does not depend on the order of LineComments).
func (pm *PHPMode) CommentStyle() lang.CommentStyle {
	return lang.CommentStyle{Line: "//"}
}

// HasMatchingExtension checks if the given file path matches any of the extensions in PHPMode.exts
func (pm *PHPMode) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	for _, validExt := range pm.exts {
		if ext == validExt {
			return true
		}
	}
	return false
}

// Formatting: there is no formatter in the editor itself, so the source is
// returned as it is and the buffer is not formatted before saving. The
// language server formats on request (ESC x lsp-format), when Phpactor has
// a formatter (php-cs-fixer) enabled.
func (pm *PHPMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

func (pm *PHPMode) IsFormattingBeforeSave() bool {
	return false
}

func (pm *PHPMode) GetDefaultTabWidth() int {
	return 4
}
func (pm *PHPMode) GetTabWidth() int {
	return pm.tabWidth
}
func (pm *PHPMode) SetTabWidth(tabWidth int) {
	pm.tabWidth = tabWidth
}

func (pm *PHPMode) GetDefaultSoftTab() bool {
	return true // 4 spaces: PSR-12
}
func (pm *PHPMode) GetSoftTab() bool {
	return pm.isSoftTab
}
func (pm *PHPMode) SetSoftTab(isSoftTab bool) {
	pm.isSoftTab = isSoftTab
}

// RecommendedColumnWidth returns the recommended column width: the soft
// limit of PSR-12.
func (pm *PHPMode) RecommendedColumnWidth() int {
	return 120
}

func (pm *PHPMode) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: as in the other modes of programming languages.
func (pm *PHPMode) ShowTrailingWhitespace() bool {
	return false
}
