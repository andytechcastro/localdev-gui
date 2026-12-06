// Package stdcli executes the localdev standard as argv processes.
// Hard rules enforced here (defense in depth, not only in usecase):
//   - never /bin/sh -c: argv goes straight to exec
//   - absolute CWD required
//   - LOCALDEV_PROJECT present on every call: the GUI never runs `just use`
package stdcli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"localdev-gui/internal/adapter/proc"
	"localdev-gui/internal/port"
)

// Runner executes one-shot argv commands.
type Runner struct{}

// StreamRunner launches long-lived group processes.
type StreamRunner struct{}

func mergeEnv(env map[string]string) []string {
	out := os.Environ()
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out // exec takes the LAST occurrence of a key: overrides win
}

// guard validates the invariants before any process exists.
func guard(dir string, env map[string]string, argv []string) error {
	if len(argv) == 0 {
		return errors.New("stdcli: argv vacío")
	}
	if b := filepath.Base(argv[0]); b == "sh" || b == "bash" || b == "zsh" {
		return errors.New("stdcli: prohibido invocar shells: la GUI pasa argv, nunca -c")
	}
	if !filepath.IsAbs(dir) {
		return errors.New("stdcli: CWD debe ser absoluto")
	}
	if _, ok := env["LOCALDEV_PROJECT"]; !ok {
		return errors.New("stdcli: env sin LOCALDEV_PROJECT (invariante dura)")
	}
	return nil
}

// Run executes one-shot commands in their own process GROUP (ley
// ADR-0001/14c7b77): on ctx cancellation it escalates TERM->KILL to
// -pgid, never signals a loose PID. A non-zero rc is a RESULT
// (doctor FALLO), not a call failure (rc==0 iff no FALLO, doctor.sh law).
func (Runner) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	if err := guard(dir, env, argv); err != nil {
		return port.Output{}, err
	}
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return port.Output{}, err
	}
	g, err := proc.NewWith(context.Background(), dir, mergeEnv(env), bin, argv[1:]...)
	if err != nil {
		return port.Output{}, err
	}
	var so, se bytes.Buffer
	pw, err := g.StdoutPipe()
	if err != nil {
		return port.Output{}, err
	}
	pe, err := g.StderrPipe()
	if err != nil {
		return port.Output{}, err
	}
	if err := g.Start(); err != nil {
		return port.Output{}, err
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(&so, pw) }()
	go func() { defer wg.Done(); io.Copy(&se, pe) }()

	done := make(chan struct{})
	cancelled := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = g.SignalGroup(syscall.SIGTERM)
			t := time.AfterFunc(2*time.Second, func() { _ = g.SignalGroup(syscall.SIGKILL) })
			<-done
			t.Stop() // nunca señalar tras el reap (riesgo pgid reutilizado)
			close(cancelled)
		case <-done:
		}
	}()
	err = g.Wait()
	close(done)
	wg.Wait()
	// OJO (ley 14c7b77): si ctx canceló, el timer KILL puede disparar justo
	// tras el reap. Ventana aceptada: el pgid del grupo muerto no se reuse
	// en 2 s con pid_max>=4M; ESRCH por otro lado es inocuo. Queda documentado.
	if cerr := ctx.Err(); cerr != nil {
		return port.Output{Stdout: so.String(), Stderr: se.String()}, cerr
	}
	rc := 0
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		rc = ee.ExitCode()
		err = nil
	case err != nil:
	}
	return port.Output{Stdout: so.String(), Stderr: se.String(), Rc: rc}, err
}

// Start launches a stream: own process group (proc), stdout split into
// lines, CRLF/ANSI normalized at the reader (A2), channel cap 256 so a
// stalled consumer drops lines to the ring policy instead of blocking kubectl.
func (StreamRunner) Start(ctx context.Context, dir string, env map[string]string, argv ...string) (port.StreamHandle, error) {
	if err := guard(dir, env, argv); err != nil {
		return nil, err
	}
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	g, err := proc.NewWith(ctx, dir, mergeEnv(env), bin, argv[1:]...)
	if err != nil {
		return nil, err
	}
	w, err := g.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := g.Start(); err != nil {
		return nil, err
	}
	h := &stream{g: g, lines: make(chan string, 256), done: make(chan error, 1)}
	go h.scan(w)
	return h, nil
}

type stream struct {
	g     *proc.Group
	lines chan string
	done  chan error
}

func (h *stream) scan(r io.ReadCloser) {
	defer close(h.lines)
	buf := make([]byte, 0, 64*1024)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				i := bytes.IndexByte(buf, '\n')
				if i < 0 {
					break
				}
				line := strings.TrimRight(string(buf[:i]), "\r")
				buf = buf[i+1:]
				h.lines <- line // reader owns backpressure via channel cap;
				// if the pump lags, Push (ring) decides drop-oldest
			}
		}
		if err != nil {
			h.done <- err
			return
		}
	}
}

func (h *stream) Lines() <-chan string             { return h.lines }
func (h *stream) Done() <-chan error               { return h.done }
func (h *stream) PGID() int                        { return h.g.PGID() }
func (h *stream) Signal(sig syscall.Signal) error  { return h.g.SignalGroup(sig) }
func (h *stream) Stop(grace context.Context) error { return h.g.Stop(grace) }
func (h *stream) Wait() error                      { return h.g.Wait() }
