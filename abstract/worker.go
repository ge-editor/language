package abstract

import (
	"path/filepath"
	"strings"
)

// --------------------
// AbstractWorker implement gecore Mode interface
// --------------------

type Worker struct {
	exts      []string
	tabWidth  int
	isSoftTab bool
}

// Name must be implemented by every mode that embeds Worker: Worker does not
// know the name of the mode it is part of.
func (aw *Worker) Name() string {
	panic("abstract.Worker: the mode does not implement Name")
}

// HasMatchingExtension checks if the given file path matches any of the extensions in exts
func (aw *Worker) HasMatchingExtension(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath)) // Get the file extension in lowercase
	for _, validExt := range aw.exts {
		if ext == strings.ToLower(validExt) { // Case-insensitive comparison
			return true
		}
	}
	return false
}

// Formatting returns source as it is: a mode without a formatter does not
// change the text.
func (aw *Worker) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

func (aw *Worker) IsFormattingBeforeSave() bool {
	return false
}

func (aw *Worker) GetDefaultTabWidth() int {
	return 4
}
func (aw *Worker) GetTabWidth() int {
	if aw.tabWidth == 0 {
		aw.tabWidth = aw.GetDefaultTabWidth()
	}
	return aw.tabWidth
}
func (aw *Worker) SetTabWidth(tabWidth int) {
	aw.tabWidth = tabWidth
}

func (aw *Worker) GetDefaultSoftTab() bool {
	return false // Hard TAB
}
func (aw *Worker) GetSoftTab() bool {
	return aw.isSoftTab
}
func (aw *Worker) SetSoftTab(isSoftTab bool) {
	aw.isSoftTab = isSoftTab
}

func (aw *Worker) RecommendedColumnWidth() int {
	return 80
}

func (aw *Worker) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: not visualized by default.
func (aw *Worker) ShowTrailingWhitespace() bool {
	return false
}
