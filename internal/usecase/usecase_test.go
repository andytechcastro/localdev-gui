package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// fakeRunner registra el argv LITERAL recibido (prueba de inyección) y
// devuelve lo que el test programe.
type fakeRunner struct {
	calls []call
	out   port.Output
}
type call struct {
	Dir  string
	Env  map[string]string
	Argv []string
}

func (f *fakeRunner) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	f.calls = append(f.calls, call{Dir: dir, Env: env, Argv: append([]string{}, argv...)})
	return f.out, nil
}

// contractFromFixture: contrato real v0.1.4 del estándar (hash en testdata).
func contractFromFixture(t *testing.T, name string) domain.Contrato {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Surfaces struct {
			Root []domain.Receta `json:"root"`
			Meta []domain.Receta `json:"meta"`
		} `json:"surfaces"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	c := domain.Contrato{Standard: "localdev", Schema: 1, Surfaces: map[string][]domain.Receta{}}
	for _, r := range w.Surfaces.Root {
		r.Surface = "root"
		c.Surfaces["root"] = append(c.Surfaces["root"], r)
	}
	for _, r := range w.Surfaces.Meta {
		r.Surface = "meta"
		c.Surfaces["meta"] = append(c.Surfaces["meta"], r)
	}
	return c
}

type stubProbe struct{ c domain.Contrato }

func (s stubProbe) Probe(ctx context.Context, tree string) (domain.Contrato, error) { return s.c, nil }

type stubLocker struct{ l domain.Lock }

func (s stubLocker) Read(ctx context.Context, metaDir, repo string) (domain.Lock, error) {
	return s.l, nil
}

var attacks = []string{
	`x'; touch /tmp/pwn-s3; #`,
	`$(touch /tmp/pwn-s3)`,
	"`touch /tmp/pwn-s3`",
	`a|touch /tmp/pwn-s3`,
	`a&&touch /tmp/pwn-s3`,
	`{"k":1}`, // llaves también prohibidas
}

// TestInjectionEveryActionPort: cadena maliciosa por cada entrada de args.
// Resultado válido: RECHAZO (ErrBadArg) o argv literal registrado — NUNCA
// shell. Y /tmp/pwn-s3 no debe existir al final (prueba física).
func TestInjectionEveryPort(t *testing.T) {
	c := contractFromFixture(t, "contract-root.json")
	for _, attack := range attacks {
		fr := &fakeRunner{}
		a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs/tree"}
		// root surface, receta con args reales del contrato
		for _, tc := range []struct {
			surface, name string
			args          []string
		}{
			{"root", "logs", []string{attack, attack}},
			{"root", "mysql", []string{attack}},
			{"meta", "logs", []string{attack}},
			{"root", "redis-cli", []string{attack}},
			{"root", "pubsub", []string{attack}},
			{"root", "new-project", []string{attack}},
		} {
			_, err := a.Run(context.Background(), "demo", tc.surface, tc.name, tc.args, "", false)
			if err != nil && !errors.Is(err, ErrBadArg) && !errors.Is(err, ErrNotDeclared) {
				t.Fatalf("%s/%s %q: err no esperada %v", tc.surface, tc.name, attack, err)
			}
			for _, cl := range fr.calls {
				if cl.Argv[0] != "just" {
					t.Fatalf("argv[0]=%q no es just", cl.Argv[0])
				}
				for _, tok := range cl.Argv {
					if tok == "-c" || tok == "sh" || tok == "bash" {
						t.Fatalf("shell en argv: %v", cl.Argv)
					}
				}
				if cl.Env["LOCALDEV_PROJECT"] != "demo" {
					t.Fatalf("env sin invariante: %v", cl.Env)
				}
				if !filepath.IsAbs(cl.Dir) {
					t.Fatalf("CWD relativo: %q", cl.Dir)
				}
			}
		}
	}
	if _, err := os.Stat("/tmp/pwn-s3"); err == nil {
		t.Fatal("INYECCIÓN materializada: /tmp/pwn-s3 existe")
	}
}

// TestDestructiveConfirm: purge/reset-db/down exigen confirm==proyecto.
func TestDestructiveConfirm(t *testing.T) {
	c := contractFromFixture(t, "contract-root.json")
	for _, name := range []string{"purge", "reset-db", "down"} {
		fr := &fakeRunner{}
		a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs"}
		_, err := a.Run(context.Background(), "demo", "root", name, nil, "", false)
		if !errors.Is(err, ErrConfirmRequired) {
			t.Fatalf("%s sin confirm debe pedir: %v", name, err)
		}
		_, err = a.Run(context.Background(), "demo", "root", name, nil, "otro", false)
		if !errors.Is(err, ErrConfirmRequired) {
			t.Fatalf("%s confirm errónea debe pedir: %v", name, err)
		}
		if len(fr.calls) != 0 {
			t.Fatalf("%s ejecutó sin confirmación: %v", name, fr.calls)
		}
		_, err = a.Run(context.Background(), "demo", "root", name, nil, "demo-x-que-no-existe", false)
		_ = err
	}
	// con confirm exacta SÍ pasa argv
	fr := &fakeRunner{}
	a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs"}
	if _, err := a.Run(context.Background(), "demo", "root", "purge", nil, "demo", false); err != nil {
		t.Fatalf("purge confirmada: %v", err)
	}
}

// TestDoctorSemaphorOnlyRC: semáforo sale del exit code, NUNCA del color.
func TestDoctorSemaphor(t *testing.T) {
	c := contractFromFixture(t, "contract-root.json")
	cases := []struct {
		rc   int
		out  string
		want domain.Verdict
	}{
		{0, "doctor: ok todo", domain.OK},
		{0, "\x1b[31mlevel=error\x1b[0m rc fue 0 (G25)", domain.OK}, // rojo ANSI != FALLO
		{0, "AVISO gap G27\nAVISO otro", domain.Warn},
		{1, "FALLO: puerto 8080 ocupado", domain.Fail},
	}
	for i, tc := range cases {
		fr := &fakeRunner{out: port.Output{Stdout: tc.out, Rc: tc.rc}}
		s := Snapshot{Runner: fr, Probe: stubProbe{c}, Locker: stubLocker{}}
		_, v, warns, err := s.Doctor(context.Background(), "/abs/tree", "demo")
		if err != nil || v != tc.want {
			t.Fatalf("case %d: v=%v want %v err=%v", i, v, tc.want, err)
		}
		if tc.want == domain.Warn && warns != 2 {
			t.Fatalf("case %d: warns=%d want 2", i, warns)
		}
		if got := fr.calls[0].Argv; strings.Join(got, " ") != "just doctor" {
			t.Fatalf("case %d: argv=%v", i, got)
		}
	}
}

// TestCleanANSICRLF: normalización universal, CRLF->LF y CSI fuera.
func TestCleanANSI(t *testing.T) {
	in := "a\x1b[38;5;196mred\x1b[0m\r\nb\x1b]0;title\x07c\r"
	got := Clean(in)
	want := "ared\nbc\n"
	if got != want {
		t.Fatalf("Clean=%q want %q", got, want)
	}
}

// TestPaletteDriftHides: contrato con receta renombrada (purge->purge-v2):
// la antigua desaparece de la palette SIN error; la nueva aparece.
func TestPaletteDriftHides(t *testing.T) {
	c := contractFromFixture(t, "contract-drift.json")
	p := Palette{Probe: stubProbe{c}}
	entries, err := p.Build(context.Background(), "/abs")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name] = true
	}
	if names["purge"] {
		t.Fatal("purge renombrada debía quedar oculta")
	}
	if !names["purge-v2"] {
		t.Fatal("purge-v2 declarada debía aparecer")
	}
	fr := &fakeRunner{}
	a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs"}
	if _, err := a.Run(context.Background(), "demo", "root", "purge", nil, "demo", false); !errors.Is(err, ErrNotDeclared) {
		t.Fatalf("ejecutar receta no declarada: %v", err)
	}
	if len(fr.calls) != 0 {
		t.Fatal("no debió ejecutarse nada")
	}
}

// TestStreamsExternNoTocar: lock ajeno vivo => ErrExternBusy, cero procesos.
func TestStreamsExternNoTocar(t *testing.T) {
	s := &Streams{Runner: failOnStart{t}, Locker: stubLocker{l: domain.Lock{Present: true, Alive: true, Pid: 4242, StartedBy: "term@host"}}}
	_, err := s.Tail(context.Background(), "/abs", "demo", "svc-go")
	if !errors.Is(err, ErrExternBusy) {
		t.Fatalf("want ErrExternBusy got %v", err)
	}
}

// TestStreamsLimit: la 5ª cola devuelve ErrLimit (4 máx).
func TestStreamsLimit(t *testing.T) {
	live := domain.Lock{} // sin lock
	s := &Streams{Runner: okStart{}, Locker: stubLocker{l: live}}
	for i := range MaxStreams {
		if _, err := s.Tail(context.Background(), "/abs", "demo", "svc"+string(rune('a'+i))); err != nil {
			t.Fatalf("tail %d: %v", i, err)
		}
	}
	if _, err := s.Tail(context.Background(), "/abs", "demo", "extra"); !errors.Is(err, ErrLimit) {
		t.Fatalf("want ErrLimit got %v", err)
	}
}

type failOnStart struct{ t *testing.T }

func (failOnStart) Start(ctx context.Context, dir string, env map[string]string, argv ...string) (port.StreamHandle, error) {
	return nil, errors.New("NO debía arrancar proceso con lock externo")
}

type okHandle struct {
	done  chan error
	lines chan string // abierta a propósito: la cola sigue viva p/ TestStreamsLimit
}

func (h okHandle) Lines() <-chan string            { return h.lines }
func (h okHandle) Done() <-chan error              { return h.done }
func (h okHandle) PGID() int                       { return 1 }
func (h okHandle) Signal(sig syscall.Signal) error { return nil }
func (h okHandle) Stop(ctx context.Context) error  { close(h.lines); return nil }
func (h okHandle) Wait() error                     { return nil }

type okStart struct{}

func (okStart) Start(ctx context.Context, dir string, env map[string]string, argv ...string) (port.StreamHandle, error) {
	return okHandle{done: make(chan error, 1), lines: make(chan string)}, nil
}
