//go:build unix

package lsp

import (
	"os/exec"
	"syscall"
)

// detachFromTerminal starts cmd in a session of its own, without a
// controlling terminal. A helper that runs in the background (a language
// server, git) and the programs it starts then cannot read or change the
// terminal of ge: they are not stopped by SIGTTOU/SIGTTIN when ge is
// suspended (C-z), and cannot put the terminal back to line input after ge
// took it again on fg. A prompt for a password, which they could not show
// anyway, fails instead of waiting.
func detachFromTerminal(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
