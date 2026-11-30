//go:build unix

package tmpl

import (
	"os/exec"
	"syscall"
)

// killTree makes the command its own process group and has cancellation
// kill the whole group: LibreOffice's launcher (oosplash) starts soffice.bin
// as a child, and killing only the launcher would leave a hung child holding
// the output pipe, so Wait would never return.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
