// Package usecase holds the application logic: snapshot, actions,
// streams, palette. It talks to the world only through internal/port.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// ErrNotDeclared: recipe absent from the contract (hidden, not an error path).
var ErrNotDeclared = errors.New("receta no declarada en el contrato")

// ansiRE strips CSI/OSC sequences. Normalization happens per reader, never
// per widget (A2), and the Verdict never trusts it (A8).
var ansiRE = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")

// Clean normalizes raw process output: CRLF -> LF, ANSI stripped.
func Clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return ansiRE.ReplaceAllString(s, "")
}

// Snapshot composes read-only state for one project.
type Snapshot struct {
	Runner port.Runner
	Probe  port.ContractProbe
	Locker port.Locker
}

// ProjectState is the dashboard row for one project.
type ProjectState struct {
	Proyecto domain.Proyecto
	Contrato domain.Contrato
	Doctor   domain.Verdict
	Warnings int
	Output   port.Output
	Locks    map[string]domain.Lock // repo -> lock state (metaDir of the project)
}

// envFor enforces the hard invariant: LOCALDEV_PROJECT on every call,
// never `just use`, never the .active file (A7).
func envFor(p string) map[string]string {
	return map[string]string{"LOCALDEV_PROJECT": p}
}

// Doctor runs `just doctor` for the active tree and maps rc -> semáforo.
// rc==0 with AVISO lines -> Warn; rc!=0 -> Fail. Colors are never trusted.
func (s Snapshot) Doctor(ctx context.Context, tree, project string) (port.Output, domain.Verdict, int, error) {
	out, err := s.Runner.Run(ctx, tree, envFor(project), "just", "doctor")
	if err != nil {
		return out, domain.NoData, 0, err
	}
	plain := Clean(out.Stdout + "\n" + out.Stderr)
	warns := 0
	for line := range strings.SplitSeq(plain, "\n") {
		if strings.Contains(line, "AVISO") {
			warns++
		}
	}
	v := domain.OK
	if out.Rc != 0 {
		v = domain.Fail
	} else if warns > 0 {
		v = domain.Warn
	}
	return out, v, warns, nil
}

// Take assembles the full read-only view of one project.
func (s Snapshot) Take(ctx context.Context, tree string, p domain.Proyecto) (ProjectState, error) {
	st := ProjectState{Proyecto: p, Locks: map[string]domain.Lock{}}
	var err error
	if st.Contrato, err = s.Probe.Probe(ctx, tree); err != nil {
		return st, fmt.Errorf("contract probe: %w", err)
	}
	out, v, warns, err := s.Doctor(ctx, tree, p.Name)
	st.Output, st.Doctor, st.Warnings = out, v, warns
	if err != nil {
		return st, fmt.Errorf("doctor: %w", err)
	}
	return st, nil
}
