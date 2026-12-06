package mode

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/ge-editor/language/lsp"
)

// The language server of JavaScript depends on the TypeScript installed:
//
//   - TypeScript 7 and later (the native port in Go) has its own language
//     server, `tsc --lsp --stdio`, and no tsserver any more.
//   - Before that, typescript-language-server wraps tsserver.
//
// typescript-language-server cannot use TypeScript 7 ("Could not find a
// valid TypeScript installation"), so the version of the tsc on PATH
// decides.

var (
	tscNativeServer = lsp.ServerConfig{Command: "tsc", Args: []string{"--lsp", "--stdio"}}
	tsServerWrapper = lsp.ServerConfig{Command: "typescript-language-server", Args: []string{"--stdio"}}
)

// tscFile finds the tsc on PATH: its path (the file a link points to) and
// the time it was written, which change when TypeScript is installed again.
// ok is false when there is none. A variable for the tests.
var tscFile = func() (key string, ok bool) {
	p, err := exec.LookPath("tsc")
	if err != nil {
		return "", false
	}
	st, err := os.Stat(p) // follows the link of npm's bin directory
	if err != nil {
		return "", false
	}
	return p + "\x00" + st.ModTime().String(), true
}

// tscVersionOutput runs `tsc --version` ("Version 7.0.2"). A variable for
// the tests.
var tscVersionOutput = func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tsc", "--version").Output()
	return string(out), err
}

// tscProbe caches the answer for the tsc it was asked for (tscFile), so
// that opening a file does not start node every time; installing another
// TypeScript is seen at the next file opened (or ESC x lsp-restart).
var tscProbe struct {
	mu     sync.Mutex
	key    string
	native bool
}

// javaScriptServer is the language server for the TypeScript on PATH.
func javaScriptServer() lsp.ServerConfig {
	if tscIsNative() {
		return tscNativeServer
	}
	return tsServerWrapper
}

// tscIsNative reports whether the tsc on PATH is TypeScript 7 or later.
func tscIsNative() bool {
	key, ok := tscFile()
	if !ok {
		return false
	}
	tscProbe.mu.Lock()
	defer tscProbe.mu.Unlock()
	if tscProbe.key == key {
		return tscProbe.native
	}
	out, err := tscVersionOutput()
	tscProbe.key = key
	tscProbe.native = err == nil && tscMajor(out) >= 7
	return tscProbe.native
}

var tscVersionRe = regexp.MustCompile(`(\d+)\.\d+`)

// tscMajor is the major version in the output of `tsc --version`, or 0.
func tscMajor(out string) int {
	m := tscVersionRe.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
