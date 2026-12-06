package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localdev-gui/internal/domain"
)

// S5 fix-round: ANSI al ring (SEC1), flag-injection (SEC2), traversal (D3).

// contractViaWire: parsea el fixture con los MISMO wire-types que el
// adapter production (domain.Receta no tiene json tags a propósito: es
// modelo puro; la conversión vive en adapter/contract).
func contractViaWire(t *testing.T, name string) domain.Contrato {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Surfaces struct {
			Root []struct {
				Name       string `json:"name"`
				Parameters []struct {
					Name     string  `json:"name"`
					Default  *string `json:"default"`
					Variadic bool    `json:"variadic"`
				} `json:"parameters"`
				Private bool   `json:"private"`
				Doc     string `json:"doc"`
			} `json:"root"`
			Meta []struct {
				Name       string `json:"name"`
				Parameters []struct {
					Name     string  `json:"name"`
					Default  *string `json:"default"`
					Variadic bool    `json:"variadic"`
				} `json:"parameters"`
				Private bool   `json:"private"`
				Doc     string `json:"doc"`
			} `json:"meta"`
		} `json:"surfaces"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	c := domain.Contrato{Standard: "localdev", Surfaces: map[string][]domain.Receta{"root": {}, "meta": {}}}
	conv := func(surface string, in []struct {
		Name       string `json:"name"`
		Parameters []struct {
			Name     string  `json:"name"`
			Default  *string `json:"default"`
			Variadic bool    `json:"variadic"`
		} `json:"parameters"`
		Private bool   `json:"private"`
		Doc     string `json:"doc"`
	}) {
		for _, r := range in {
			rc := domain.Receta{Name: r.Name, Private: r.Private, Doc: r.Doc, Surface: surface}
			for _, p := range r.Parameters {
				rc.Params = append(rc.Params, domain.Param{Name: p.Name, Default: p.Default, Variadic: p.Variadic})
			}
			c.Surfaces[surface] = append(c.Surfaces[surface], rc)
		}
	}
	conv("root", w.Surfaces.Root)
	conv("meta", w.Surfaces.Meta)
	return c
}

func TestRingNeverSeesANSI(t *testing.T) {
	s := &Streams{Runner: okStart{}, Locker: stubLocker{}}
	tl, err := s.Tail(context.Background(), "/abs", "demo", "svc")
	if err != nil {
		t.Fatal(err)
	}
	raw := "x\x1b[31mRED\x1b[0m \x1b]52;c;dGV4dA==\x07y\r"
	tl.R.Push(Clean(raw))
	got := tl.R.Tail(1)[0]
	for _, bad := range []string{"\x1b", "52;", "\x07", "\r"} {
		if strings.Contains(got, bad) {
			t.Fatalf("escape %q sobrevivió al anillo: %q", bad, got)
		}
	}
	if got != "xRED y\n" { // Clean convierte \r final en \n (normalización universal)
		t.Fatalf("Clean=%q", got)
	}
}

// TestTailRejectsFlagAndTraversal: just 1.59 no tiene separador fiable
// (medido: `--` consumido) => el control es por nombre de arg.
func TestTailRejectsFlagAndTraversal(t *testing.T) {
	for _, bad := range []string{"--kubeconfig=/tmp/x", "-n", "../../etc", "a/b", "~x", "x'; touch /tmp/pwn-s5; #", "$IFS", "."} {
		s := &Streams{Runner: failOnStart{t}, Locker: stubLocker{}}
		if _, err := s.Tail(context.Background(), "/abs", "demo", bad); !errors.Is(err, ErrBadArg) {
			t.Fatalf("%q debió rechazarse (err=%v)", bad, err)
		}
	}
	if _, err := os.Stat("/tmp/pwn-s5"); err == nil {
		t.Fatal("/tmp/pwn-s5 existe")
	}
	s := &Streams{Runner: okStart{}, Locker: stubLocker{}}
	if _, err := s.Tail(context.Background(), "/abs", "demo", "svc-go"); err != nil {
		t.Fatalf("svc-go sano: %v", err)
	}
}

// TestTraversalProjectArgs: upgrade/new-project solo con nombres del
// estándar; '../../escape' y variantes mueren ANTES de argv.
func TestTraversalProjectArgs(t *testing.T) {
	c := contractViaWire(t, "contract-root.json")
	for _, bad := range []string{"../../escape", "a/b", "-x", "x'; touch /tmp/pwn-s5; #", "~home", "UPPER", "u"} {
		fr := &fakeRunner{}
		a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs"}
		_, err := a.Run(context.Background(), "demo", "root", "upgrade-project", []string{bad, "--check"}, "", false)
		if !errors.Is(err, ErrBadArg) {
			t.Fatalf("%q debió rechazarse: %v", bad, err)
		}
		if len(fr.calls) != 0 {
			t.Fatalf("%q ejecutó algo: %v", bad, fr.calls)
		}
	}
	fr := &fakeRunner{}
	a := Actions{Runner: fr, Probe: stubProbe{c}, Tree: "/abs"}
	if _, err := a.Run(context.Background(), "demo", "root", "upgrade-project", []string{"demo", "--check"}, "", false); err != nil {
		t.Fatalf("upgrade legitimo: %v", err)
	}
	want := []string{"just", "upgrade-project", "demo", "--check"}
	if strings.Join(fr.calls[0].Argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv=%v want %v", fr.calls[0].Argv, want)
	}
	if _, err := a.Run(context.Background(), "demo", "root", "upgrade-project", []string{"demo", "--apply; rm -rf /"}, "", false); !errors.Is(err, ErrBadArg) {
		t.Fatal("modo fuera de enum debió rechazarse")
	}
}

// TestValidProjectName: tabla directa del validador compartido.
func TestValidProjectName(t *testing.T) {
	for _, ok := range []string{"demo", "ab", "svc-2", "mi-proyecto"} {
		if !ValidProjectName(ok) {
			t.Fatalf("%q válida rechazada", ok)
		}
	}
	for _, bad := range []string{"a", "A-b", "a/b", "..", "~x", "x y", "-x", strings.Repeat("z", 22)} {
		if ValidProjectName(bad) {
			t.Fatalf("%q inválida aceptada", bad)
		}
	}
}
