//go:build unix

package process

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// sysState is empty on Unix: the process group is the tree.
type sysState struct{}

// prepare puts the child in a new process group led by itself.
func (sysState) prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (sysState) attach(*os.Process) error { return nil }

func (sysState) release() {}

// interrupt sends SIGTERM to the whole group.
func (sysState) interrupt(p *os.Process) error {
	return signalGroup(p, syscall.SIGTERM)
}

// killTree sends SIGKILL to the whole group. A group that is already gone
// is not an error.
func (sysState) killTree(p *os.Process) error {
	return signalGroup(p, syscall.SIGKILL)
}

func signalGroup(p *os.Process, sig syscall.Signal) error {
	if p == nil {
		return nil
	}
	err := syscall.Kill(-p.Pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}
