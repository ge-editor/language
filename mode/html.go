package mode

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/lang"
)

// --------------------
// HTMLMode implement gecore Mode interface
// --------------------

// NewHTMLMode is the mode of .html and .htm files. The syntax is colored by
// the tree-sitter grammar of HTML (language/treesitter/html.go, with
// `-tags cts`), the code of its <script> elements by the one of JavaScript.
func NewHTMLMode() lang.Mode {
	return &HTMLMode{
		exts:      []string{".html", ".htm", ".xhtml"},
		tabWidth:  2,
		isSoftTab: true,
	}
}

type HTMLMode struct {
	exts      []string
	tabWidth  int
	isSoftTab bool
}

// Name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/html.go.
func (hm *HTMLMode) Name() string {
	return "HTML"
}

// htmlDelimiters: the comments are checked by the spell check. The text of
// the elements is prose too, but the delimiters cannot tell it from the tags.
var htmlDelimiters = &lang.Delimiters{
	BlockComments: []lang.BlockDelimiter{{Open: "<!--", Close: "-->"}},
}

// SpellDelimiters implements lang.SpellDelimiterProvider.
func (hm *HTMLMode) SpellDelimiters() *lang.Delimiters { return htmlDelimiters }

// CommentStyle implements lang.CommentStyleProvider: how a comment is
// written, for the comment-region command.
func (hm *HTMLMode) CommentStyle() lang.CommentStyle {
	return lang.CommentStyle{Block: &lang.BlockDelimiter{Open: "<!--", Close: "-->"}}
}

// HasMatchingExtension checks if the given file path matches any of the extensions in HTMLMode.exts
func (hm *HTMLMode) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	for _, validExt := range hm.exts {
		if ext == validExt {
			return true
		}
	}
	return false
}

// Formatting: there is no formatter for HTML in the editor, so the source is
// returned as it is and the buffer is not formatted before saving.
func (hm *HTMLMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

func (hm *HTMLMode) IsFormattingBeforeSave() bool {
	return false
}

func (hm *HTMLMode) GetDefaultTabWidth() int {
	return 2
}
func (hm *HTMLMode) GetTabWidth() int {
	return hm.tabWidth
}
func (hm *HTMLMode) SetTabWidth(tabWidth int) {
	hm.tabWidth = tabWidth
}

func (hm *HTMLMode) GetDefaultSoftTab() bool {
	return true // Spaces, as Prettier does
}
func (hm *HTMLMode) GetSoftTab() bool {
	return hm.isSoftTab
}
func (hm *HTMLMode) SetSoftTab(isSoftTab bool) {
	hm.isSoftTab = isSoftTab
}

// RecommendedColumnWidth follows the default print width of Prettier.
func (hm *HTMLMode) RecommendedColumnWidth() int {
	return 100
}

func (hm *HTMLMode) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: nothing removes trailing whitespace on save, so it
// is shown.
func (hm *HTMLMode) ShowTrailingWhitespace() bool {
	return false
}
