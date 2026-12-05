// Package proc runs child process trees in their own process group so
// that a single signal reaches every descendant (just -> bash -cu -> script).
package proc

import (
	"os/exec"
	"syscall"
)

// Group is a child process started with Setpgid: it becomes the leader
// of a new process group, so its descendants inherit the pgid.
type Group struct {
	cmd *exec.Cmd
}

// Start launches name/args in a new process group.
func Start(name string, args ...string) (*Group, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Group{cmd: cmd}, nil
}

// PGID returns the child's process group id (== child pid, it is leader).
func (g *Group) PGID() int { return g.cmd.Process.Pid }

// PID returns the child pid.
func (g *Group) PID() int { return g.cmd.Process.Pid }

// SignalGroup sends sig to the whole group (negative pid).
func (g *Group) SignalGroup(sig syscall.Signal) error {
	return syscall.Kill(-g.cmd.Process.Pid, sig)
}

// Wait reaps the child.
func (g *Group) Wait() error { return g.cmd.Wait() }
