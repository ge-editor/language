package mode

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/language/lsp"
)

// --------------------
// CMode implement gecore Mode interface
// --------------------

// CMode is the mode of C and of C++. The two share everything but their
// name, extensions and languageId: the tabs, the comments and strings (the
// delimiters of the prose), the formatter (clang-format) and the language
// server (clangd), which serves both languages from one process per project.
//
//	NewCMode    .c                         "C"    c
//	NewCppMode  .cc .cpp .cxx .hpp ...     "C++"  cpp
//
// A .h file is either: see headerIsCpp.
//
// The name is also the key of the syntax parser (editorleaf/syntax.Register,
// matched case-insensitively): see language/treesitter/c.go.
type CMode struct {
	name       string
	languageID string
	exts       []string
	cppHeader  bool // the mode of the .h files that headerIsCpp says are C++
	tabWidth   int
	isSoftTab  bool
}

// NewCMode is the mode of .c files, and of the .h files of a C project.
func NewCMode() lang.Mode {
	return newCMode("C", "c", false, ".c", ".i")
}

// NewCppMode is the mode of the C++ sources and headers, and of the .h
// files of a C++ project (or of a directory where nothing tells).
func NewCppMode() lang.Mode {
	return newCMode("C++", "cpp", true,
		".cc", ".cpp", ".cxx", ".c++", ".cp",
		".hh", ".hpp", ".hxx", ".h++",
		".ipp", ".tpp", ".txx", ".inl",
		".cppm", ".ixx", ".ii")
}

func newCMode(name, languageID string, cppHeader bool, exts ...string) *CMode {
	return &CMode{
		name:       name,
		languageID: languageID,
		exts:       exts,
		cppHeader:  cppHeader,
		tabWidth:   4,
		isSoftTab:  true,
	}
}

func (cm *CMode) Name() string { return cm.name }

// LSPLanguageID and LSPServer implement lsp.LanguageServerProvider.
//
// clangd reads the compile flags of the project from compile_commands.json
// (or compile_flags.txt), which it finds above the file or in a build/
// directory there. The decorators of header insertion are turned off: they
// are a mark (• or a space) in front of every label of the completion list.
func (cm *CMode) LSPLanguageID() string { return cm.languageID }

func (cm *CMode) LSPServer() lsp.ServerConfig { return clangdServer }

var clangdServer = lsp.ServerConfig{
	Command: "clangd",
	Args:    []string{"--header-insertion-decorators=false"},
}

// cDelimiters: where the prose of a C or C++ file is. The character literal
// is there as code, so that '"' does not start a string. A raw string of C++
// (R"x(...)x") is not known to them: its quotes are taken as a plain string.
var cDelimiters = &lang.Delimiters{
	LineComments:  []string{"//"},
	BlockComments: []lang.BlockDelimiter{{Open: "/*", Close: "*/"}},
	Strings: []lang.StringDelimiter{
		{Open: `"`, Close: `"`, Escape: '\\'},
		{Open: `'`, Close: `'`, Escape: '\\', Code: true},
	},
}

// SpellDelimiters implements lang.SpellDelimiterProvider: the spell check
// looks at the comments and strings.
func (cm *CMode) SpellDelimiters() *lang.Delimiters { return cDelimiters }

// HasMatchingExtension checks if the given file path matches any of the
// extensions of the mode; a .h file goes to C or C++ by headerIsCpp, and a .C
// file (upper case: the C++ source of old Unix compilers) to C++.
func (cm *CMode) HasMatchingExtension(filePath string) bool {
	raw := filepath.Ext(filePath)
	if raw == ".C" {
		return cm.cppHeader
	}
	ext := strings.ToLower(raw)
	if ext == ".h" {
		return headerIsCpp(filePath) == cm.cppHeader
	}
	for _, validExt := range cm.exts {
		if ext == validExt {
			return true
		}
	}
	return false
}

var (
	cSourceExts   = map[string]bool{".c": true}
	cppSourceExts = map[string]bool{
		".cc": true, ".cpp": true, ".cxx": true, ".c++": true,
		".hh": true, ".hpp": true, ".hxx": true, ".h++": true,
	}
)

// headerIsCpp tells whether a .h file is C++: when its directory has C++
// files, it is; when it has C files and no C++ files, it is C; when there is
// neither (or the directory cannot be read), it is C++, as in VS Code and
// clangd (and the C++ grammar reads C headers well). ESC x language changes
// a wrong guess. A variable for the tests.
var headerIsCpp = func(path string) bool {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return true
	}
	hasC := false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw := filepath.Ext(e.Name())
		if raw == ".C" { // the C++ source of old Unix compilers
			return true
		}
		ext := strings.ToLower(raw)
		if cppSourceExts[ext] {
			return true
		}
		if cSourceExts[ext] {
			hasC = true
		}
	}
	return !hasC
}

// Formatting: without the path of the file, clang-format cannot find the
// .clang-format of the project, so the source is returned as it is. The
// buffer is formatted by FormattingFile when it is saved.
func (cm *CMode) Formatting(source []byte) ([]byte, error) {
	return source, nil
}

// IsFormattingBeforeSave: the buffer goes to clang-format before it is
// saved (FormattingFile), but only a project that has a .clang-format is
// formatted.
func (cm *CMode) IsFormattingBeforeSave() bool {
	return true
}

// FormattingFile implements lang.FileFormatter: clang-format with the
// .clang-format (or _clang-format) found from the directory of path up.
// Where there is none, the source comes back as it is (--fallback-style=none):
// a file of a project that did not ask for a style is not rewritten in the
// style of LLVM. Without clang-format on PATH, or with a .clang-format it
// cannot read, the error makes the buffer be saved as it is.
func (cm *CMode) FormattingFile(path string, source []byte) ([]byte, error) {
	if path == "" {
		return source, nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return clangFormat(path, source)
}

// clangFormat runs clang-format on source as if it were the file path. A
// variable for the tests.
var clangFormat = func(path string, source []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "clang-format",
		"--style=file",
		"--fallback-style=none",
		"--assume-filename="+path,
	)
	cmd.Dir = filepath.Dir(path)
	cmd.Stdin = bytes.NewReader(source)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("clang-format: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("clang-format: %w", err)
	}
	return stdout.Bytes(), nil
}

func (cm *CMode) GetDefaultTabWidth() int {
	return 4
}
func (cm *CMode) GetTabWidth() int {
	return cm.tabWidth
}
func (cm *CMode) SetTabWidth(tabWidth int) {
	cm.tabWidth = tabWidth
}

func (cm *CMode) GetDefaultSoftTab() bool {
	return true // Spaces, as VS Code does; a .clang-format decides on save
}
func (cm *CMode) GetSoftTab() bool {
	return cm.isSoftTab
}
func (cm *CMode) SetSoftTab(isSoftTab bool) {
	cm.isSoftTab = isSoftTab
}

// RecommendedColumnWidth returns the recommended column width.
// It follows the default ColumnLimit of clang-format.
func (cm *CMode) RecommendedColumnWidth() int {
	return 80
}

func (cm *CMode) PageLineCount() int {
	return 60
}

// ShowTrailingWhitespace: as in the other modes of programming languages.
func (cm *CMode) ShowTrailingWhitespace() bool {
	return false
}
