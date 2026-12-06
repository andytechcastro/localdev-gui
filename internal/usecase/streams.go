package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"localdev-gui/internal/port"
	"localdev-gui/internal/ring"
)

// MaxStreams is the hard ceiling of concurrent tails (16 GB laptops already
// carry k3d+docker+IDE; each kubectl logs -f costs 25-35 MB, memo A5).
const MaxStreams = 4

// ErrExternBusy: another process (GUI or terminal) holds the repo lock and
// is alive. Policy (owner ruling): badge "no tocar", never start a second
// dev, never steal the lock.
var ErrExternBusy = errors.New("repo bloqueado por proceso externo (no tocar)")

// ErrLimit: MaxStreams reached.
var ErrLimit = errors.New("límite de colas de log alcanzado")

// RingCap is the retained-lines bound per stream (measured S2: unbounded
// grows +33 MiB per 200k lines; capped, RSS stays flat).
const RingCap = 5000

// safeLogArg: nombre k8s-ish de svc/pod/ns (dns-1123 parcial), nada de
// flags ni rutas.
var safeLogArg = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

// Streams owns the log tails: ring buffers + at most MaxStreams live
// processes. UI-agnostic: pump reads from the ring, never from the process.
type Streams struct {
	Runner port.StreamRunner
	Locker port.Locker

	mu     sync.Mutex
	active map[string]*Tail // key: project/repo
}

// Tail is one live log stream with its bounded ring.
type Tail struct {
	Project string
	Repo    string
	R       *ring.Ring
	handle  port.StreamHandle
	done    chan struct{}
}

// Status reports retained/total for the "mostrando N de M líneas" label.
func (t *Tail) Status() (retained, total int) { return t.R.Len(), t.R.Total() }

// Closed reports whether the underlying process ended (EOF/cancel).
// v0.1 policy (labeled): no auto-reconnect; the UI shows Reintentar.
func (t *Tail) Closed() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// Tail starts `just logs <args...>` for a repo, honoring the external-lock
// rule and the stream ceiling. The returned Tail receives lines until the
// process ends or Stop is called.
func (s *Streams) Tail(ctx context.Context, tree, project string, args ...string) (*Tail, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: logs exige al menos <svc>", ErrBadArg)
	}
	// S5-SEC2: sin separador fiable en just 1.59, el arg viaja solo si es
	// nombre sano (svc/pod k8s): sin '-', '/', '\', '~', '.',; ni comillas.
	for _, a := range args {
		if !safeLogArg.MatchString(a) {
			return nil, fmt.Errorf("%w: %q no es nombre de svc/pod", ErrBadArg, a)
		}
	}
	repo := args[0]
	key := project + "/" + repo

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		s.active = map[string]*Tail{}
	}
	if t, ok := s.active[key]; ok {
		return t, nil // idempotent: one tail per project/repo
	}
	if len(s.active) >= MaxStreams {
		return nil, ErrLimit
	}
	if s.Locker != nil {
		lock, err := s.Locker.Read(ctx, ProjectMeta(tree, project), repo)
		if err != nil {
			return nil, fmt.Errorf("lock probe: %w", err)
		}
		if lock.Present && lock.Alive {
			return nil, fmt.Errorf("%w: pid %d por %s", ErrExternBusy, lock.Pid, lock.StartedBy)
		}
	}

	env := map[string]string{"LOCALDEV_PROJECT": project}
	argv := append([]string{"just", "logs"}, args...)
	h, err := s.Runner.Start(ctx, tree, env, argv...)
	if err != nil {
		return nil, err
	}
	t := &Tail{Project: project, Repo: repo, R: ring.New(RingCap), handle: h, done: make(chan struct{})}
	s.active[key] = t
	go t.pump(h, func() {
		s.mu.Lock()
		delete(s.active, key)
		s.mu.Unlock()
	})
	return t, nil
}

// pump copies lines into the ring until the handle closes; never blocks
// (ring.Push is non-blocking by construction, A5-inv1). Single consumer:
// the ring IS the fan-out point, the channel is not shared.
func (t *Tail) pump(h port.StreamHandle, onEnd func()) {
	go func() {
		defer onEnd()
		defer close(t.done)
		for line := range h.Lines() {
			t.R.Push(Clean(line)) // S5-SEC1: el ring NUNCA ve ANSI crudo (port.go lo promete)
		}
	}()
}

// Stop ends one tail with the escalating group kill (never INT-only).
func (s *Streams) Stop(ctx context.Context, project, repo string) error {
	key := project + "/" + repo
	s.mu.Lock()
	t, ok := s.active[key]
	if ok {
		delete(s.active, key)
	}
	s.mu.Unlock()
	if !ok {
		return nil
	}
	g, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return t.handle.Stop(g)
}

// Active lists current tail keys (for the "N/4 colas activas" counter).
func (s *Streams) Active() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.active))
	for k := range s.active {
		out = append(out, k)
	}
	return out
}
