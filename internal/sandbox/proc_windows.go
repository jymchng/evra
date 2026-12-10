//go:build windows

package sandbox

import "os/exec"

// setProcessGroup is a no-op on Windows; process-group semantics differ and
// the sandbox never runs there in production.
func setProcessGroup(cmd *exec.Cmd) {}

// killProcessGroup terminates the direct child only.
func killProcessGroup(pid int) error {
	p, err := exec.Command("taskkill", "/T", "/F", "/PID", itoa(pid)).CombinedOutput()
	_ = p
	return err
}

// shellPath is the interpreter used to run model-authored commands.
const shellPath = "cmd"

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// shellArg returns the flag that makes the shell read a command string.
func shellArg() string { return "/C" }
