// Package proc owns child process groups: Setpgid start and the
// escalating kill (TERM -> wait -> KILL) measured necessary in S2
// (SIGINT alone leaves backgrounded bash children alive: POSIX puts
// SIG_IGN on INT/QUIT for & jobs, inherited across exec).
package proc

import (
	"context"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Group is a child process started in its own process group.
type Group struct {
	cmd *exec.Cmd
}

// Start prepares a command with platform process-group attributes.
// Env/dir must be set before Start; use StartWith for the full form.
func StartWith(ctx context.Context, dir string, env []string, name string, args ...string) (*Group, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.SysProcAttr = sysProcAttr()
	cmd.Cancel = func() error { return SignalGroup(cmd, syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Group{cmd: cmd}, nil
}

// Start keeps the spike-era signature (no ctx/dir/env).
func Start(name string, args ...string) (*Group, error) {
	return StartWith(context.Background(), "", os.Environ(), name, args...)
}

func (g *Group) PGID() int                          { return g.cmd.Process.Pid }
func (g *Group) PID() int                           { return g.cmd.Process.Pid }
func (g *Group) Wait() error                        { return g.cmd.Wait() }
func (g *Group) StdoutPipe() (io.ReadCloser, error) { return g.cmd.StdoutPipe() }
func (g *Group) SetEnv(env []string)                { g.cmd.Env = env }
func (g *Group) SetDir(dir string)                  { g.cmd.Dir = dir }

// SignalGroup sends sig to every member of the group (negative pid).
func SignalGroup(cmd *exec.Cmd, sig syscall.Signal) error {
	return syscall.Kill(-cmd.Process.Pid, sig)
}

// SignalGroup sends sig to this group.
func (g *Group) SignalGroup(sig syscall.Signal) error { return SignalGroup(g.cmd, sig) }

// Stop escalates: SIGTERM to the group, wait until grace is done, then
// SIGKILL the group. Returns the wait error of the leader.
func (g *Group) Stop(grace context.Context) error {
	_ = g.SignalGroup(syscall.SIGTERM)
	if grace == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		grace = ctx
	}
	waited := make(chan error, 1)
	go func() { waited <- g.Wait() }()
	select {
	case err := <-waited:
		return err
	case <-grace.Done():
		_ = g.SignalGroup(syscall.SIGKILL)
		return <-waited
	}
}
