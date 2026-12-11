//go:build unix

package sandbox

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcessGroup puts the child in its own process group so a timeout can
// kill grandchildren too.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup kills the whole process group led by pid.
func killProcessGroup(pid int) error {
	return syscall.Kill(-pid, syscall.SIGKILL)
}

// shellPath is the interpreter used to run model-authored commands:
// ONLYBASH_SHELL (Claude Code's CLAUDE_CODE_SHELL), else /bin/sh.
var shellPath = func() string {
	if s := os.Getenv("ONLYBASH_SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}()

// shellArg returns the flag that makes the shell read a command string.
func shellArg() string { return "-c" }
