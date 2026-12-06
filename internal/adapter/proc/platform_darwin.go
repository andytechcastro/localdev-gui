//go:build darwin

package proc

import "syscall"

// sysProcAttr puts the child in its own process group.
// DECLARED SCOPE (S3): darwin COMPILES (GOOS=darwin go vet/build must pass)
// but has NO execution evidence from this machine; k8s/k3d macOS is itself
// unproven per GAPS G12. Do not claim runtime proof from this package.
func sysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
