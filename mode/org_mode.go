package mode

import (
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/lang"
)

// --------------------
// OrgMode implement gecore Mode interface
// --------------------

func NewOrgMode() lang.Mode {
	return &OrgMode{
		exts:      []string{".org"},
		tabWidth:  8,
		isSoftTab: true,
	}
}

type OrgMode struct {
	exts      []string
	tabWidth  int
	isSoftTab bool
}

func (org *OrgMode) Name() string {
	return "Org"
}

// HasMatchingExtension checks if the given file path matches any of the extensions in OrgMode.exts
func (org *OrgMode) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath)) // Get the file extension in lowercase
	for _, validExt := range org.exts {
		if ext == strings.ToLower(validExt) { // Case-insensitive comparison
			return true
		}
	}
	return false
}

// Formatting returns source as it is: Org has no formatter.
func (org *OrgMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

func (org *OrgMode) IsFormattingBeforeSave() bool {
	return false
}

// GetDefaultTabWidth is 8, as Org requires (the indentation of lists and
// blocks is counted with tabs of 8).
func (org *OrgMode) GetDefaultTabWidth() int {
	return 8
}
func (org *OrgMode) GetTabWidth() int {
	return org.tabWidth
}
func (org *OrgMode) SetTabWidth(tabWidth int) {
	org.tabWidth = tabWidth
}

func (org *OrgMode) GetDefaultSoftTab() bool {
	return true // spaces, as Org writes its indentation
}
func (org *OrgMode) GetSoftTab() bool {
	return org.isSoftTab
}
func (org *OrgMode) SetSoftTab(isSoftTab bool) {
	org.isSoftTab = isSoftTab
}

// RecommendedColumnWidth returns the recommended column width.
// It currently follows the default width used by golines.
func (org *OrgMode) RecommendedColumnWidth() int {
	return 80
}

func (org *OrgMode) PageLineCount() int {
	return 60
}

func (org *OrgMode) ShowTrailingWhitespace() bool {
	return false
}

// CommentStyle implements lang.CommentStyleProvider: how a comment is
// written, for the comment-region command.
func (org *OrgMode) CommentStyle() lang.CommentStyle {
	return lang.CommentStyle{Line: "#"}
}
