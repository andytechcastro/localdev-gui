// Package port defines the driven-side interfaces the use cases need.
// Implementations live in internal/adapter/*; nothing here imports os/exec.
package port

import (
	"context"
	"syscall"

	"localdev-gui/internal/domain"
)

// Output is a finished argv execution.
type Output struct {
	Stdout string
	Stderr string
	Rc     int
}

// Runner executes argv (never a shell string) in a directory with env.
type Runner interface {
	Run(ctx context.Context, dir string, env map[string]string, argv ...string) (Output, error)
}

// ProcHandle is a live child group. Stop is the escalating kill:
// TERM -> wait -> KILL (measured in S2: SIGINT alone leaves backgrounded
// bash children alive because they inherit SIG_IGN).
type ProcHandle interface {
	PGID() int
	Signal(sig syscall.Signal) error
	Stop(grace context.Context) error // escalada TERM->KILL; grace rige la espera
	Wait() error
}

// StreamRunner launches a long-lived argv process whose stdout arrives
// line-by-line, normalized (CRLF->LF, ANSI stripped at the reader).
type StreamRunner interface {
	Start(ctx context.Context, dir string, env map[string]string, argv ...string) (StreamHandle, error)
}

// StreamHandle feeds one process. Lines() closes when the process ends.
type StreamHandle interface {
	Lines() <-chan string
	Done() <-chan error
	ProcHandle
}

// ContractProbe reads the CLI contract of a standard tree.
type ContractProbe interface {
	Probe(ctx context.Context, tree string) (domain.Contrato, error)
}

// Locker inspects per-repo dev locks without executing dev commands.
type Locker interface {
	Read(ctx context.Context, metaDir, repo string) (domain.Lock, error)
}
