package contract

import (
	"context"
	"strings"
	"testing"

	"localdev-gui/internal/port"
)

type scripted struct {
	calls int
	out   port.Output
	dump  port.Output
}

func (s *scripted) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	s.calls++
	if s.calls == 1 {
		return s.out, nil
	}
	return s.dump, nil
}

var dumpOK = port.Output{Stdout: `{"recipes":{"up":{"private":false}}}`, Rc: 0}

// N1/S5: rc=2 con DEGENERADO => error etiquetado, CERO fallback a template.
func TestDegenerateNoFallback(t *testing.T) {
	s := &scripted{out: port.Output{Rc: 2, Stderr: "contract: DEGENERADO — 0 recetas en /x/meta/justfile (justfile roto o vacio)"}}
	p := &Probe{Runner: s}
	_, err := p.Probe(context.Background(), "/tree")
	if err == nil {
		t.Fatal("rc=2 DEGENERADO debe dar error, no palette fantasma")
	}
	if !strings.Contains(err.Error(), "degenerado") {
		t.Fatalf("mensaje no etiquetado: %v", err)
	}
	if s.calls != 1 {
		t.Fatalf("fallback ejecutado (%d calls): prohibido en DEGENERADO", s.calls)
	}
}

// rc=3 falta herramienta => error, sin fallback.
func TestMissingToolRc3(t *testing.T) {
	s := &scripted{out: port.Output{Rc: 3, Stderr: "contract: jq no esta instalado (dependencia dura)"}}
	p := &Probe{Runner: s}
	_, err := p.Probe(context.Background(), "/tree")
	if err == nil || !strings.Contains(err.Error(), "rc=3") {
		t.Fatalf("want error rc=3 got %v", err)
	}
	if s.calls != 1 {
		t.Fatal("no debe volcarse a dumps con herramienta ausente")
	}
}

// pre-v0.1.4: just dice rc=2 "does not contain recipe" => fallback CON aviso.
func TestOldStandardFallbackWithWarning(t *testing.T) {
	s := &scripted{out: port.Output{Rc: 2, Stderr: "error: justfile does not contain recipe `contract`"}, dump: dumpOK}
	p := &Probe{Runner: s}
	c, err := p.Probe(context.Background(), "/tree")
	if err != nil {
		t.Fatalf("fallback esperado: %v", err)
	}
	if len(c.Warnings) == 0 {
		t.Fatal("fallback debe dejar aviso visible (no silencioso)")
	}
	if s.calls < 2 {
		t.Fatal("fallback no corrió dumps")
	}
}
