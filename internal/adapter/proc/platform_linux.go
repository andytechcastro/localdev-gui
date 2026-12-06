//go:build linux

package proc

import "syscall"

// sysProcAttr puts the child in its own group so one signal reaches
// the whole just -> bash -cu -> script tree (linux, EXECUTED in tests).
func sysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
