package contract

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localdev-gui/internal/port"
)

// recRunner is a scripted runner for adapter tests.
type recRunner struct {
	out   port.Output
	err   error
	calls [][]string
}

func (r *recRunner) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	r.calls = append(r.calls, append([]string{dir}, argv...))
	return r.out, r.err
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", name))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return b
}

// TestParseRealContract: fixture = `just contract` LIVE del estándar
// v0.1.4 (ver hash en testdata/SHA256SUMS). 22 root + 15 meta, aridad,
// defaults, doc. Campos extra deben ignorarse (añadidos abajo).
func TestParseRealContract(t *testing.T) {
	b := fixture(t, "contract-root.json")
	// tolerancia a campos extra: inyectamos uno desconocido
	b = []byte(strings.Replace(string(b), `"schema": 1,`, `"schema": 1, "unknown_future_field": {"x": [1,2]},`, 1))
	c, err := parse(b)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(c.Surfaces["root"]) != 22 || len(c.Surfaces["meta"]) != 15 {
		t.Fatalf("surfaces=%d/%d want 22/15", len(c.Surfaces["root"]), len(c.Surfaces["meta"]))
	}
	if c.Schema != 1 || c.Standard != "localdev" {
		t.Fatalf("schema=%d standard=%q", c.Schema, c.Standard)
	}
	r := c.Declared("root", "mysql")
	if r == nil || r.Params[0].Name != "q" || r.Params[0].Default == nil || *r.Params[0].Default != "SHOW DATABASES;" {
		t.Fatalf("mysql param default mal: %+v", r)
	}
	if np := c.Declared("root", "new-project"); np == nil || np.Params[0].Default != nil {
		t.Fatalf("new-project name debe ser obligatorio (default null)")
	}
	if len(c.Projects) == 0 || c.Projects[0].Name != "demo" {
		t.Fatalf("projects=%v", c.Projects)
	}
}

// TestProbeUsesJustContract: rc=0 => se parsea stdout de `just contract`.
func TestProbeUsesJustContract(t *testing.T) {
	rr := &recRunner{out: port.Output{Stdout: string(fixture(t, "contract-root.json")), Rc: 0}}
	p := &Probe{Runner: rr}
	c, err := p.Probe(context.Background(), "/tree")
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(c.Surfaces["root"]) != 22 {
		t.Fatalf("root=%d", len(c.Surfaces["root"]))
	}
	if got := rr.calls[0]; got[0] != "/tree" || strings.Join(got[1:], " ") != "just contract" {
		t.Fatalf("argv=%v want just contract en /tree", got)
	}
}

// TestProbeFallbackDump: contract ausente (rc=2, estandar pre-v0.1.4) =>
// fallback a `just --dump --dump-format json` del root y template justfile.
func TestProbeFallbackDump(t *testing.T) {
	dump := `{"recipes":{"up":{"doc":"sube","parameters":[{"name":"x","default":null,"variadic":false}],"private":false},"_h":{"private":true}}}`
	rr := &recRunner{}
	p := &Probe{Runner: rr}
	// script: primera llamada (just contract) falla; luego dumps OK
	seq := 0
	fn := runFunc(func(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
		seq++
		if seq == 1 {
			return port.Output{Rc: 2, Stderr: "error: justfile does not contain recipe `contract`"}, nil
		}
		return port.Output{Stdout: dump, Rc: 0}, nil
	})
	p.Runner = fn
	c, err := p.Probe(context.Background(), "/tree")
	if err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if len(c.Surfaces["root"]) != 2 || c.Declared("root", "up") == nil {
		t.Fatalf("fallback root=%v", c.Surfaces["root"])
	}
	if c.Declared("root", "_h") == nil || !c.Declared("root", "_h").Private {
		t.Fatalf("private debe marcarse (luego palette lo oculta)")
	}
	if seq < 2 {
		t.Fatalf("fallback no ejecutó dump: calls=%d", seq)
	}
}

// runFunc adaptador func->port.Runner
type runFunc func(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error)

func (f runFunc) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	return f(ctx, dir, env, argv...)
}
