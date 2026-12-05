//go:build !unix

package lsp

import "os/exec"

// detachFromTerminal does nothing where there is no job control (Windows).
func detachFromTerminal(cmd *exec.Cmd) {}
