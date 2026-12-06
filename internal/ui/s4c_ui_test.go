//go:build linux

package ui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
	"localdev-gui/internal/usecase"
)

type spyRunner struct {
	mu    sync.Mutex
	calls int
}

func (s *spyRunner) Run(ctx context.Context, dir string, env map[string]string, argv ...string) (port.Output, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	return port.Output{Rc: 0}, nil
}

func (s *spyRunner) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func findButtons(o fyne.CanvasObject, out *[]*widget.Button) {
	switch v := o.(type) {
	case *widget.Button:
		*out = append(*out, v)
	case *fyne.Container:
		for _, c := range v.Objects {
			findButtons(c, out)
		}
	}
}

// P0.1 UI: tap en destructiva de Servicios ABRE diálogo de nombre y NO
// ejecuta nada (el bug que borró demo-dev: aquí era físicamente imposible
// testearlo porque no había guard; ahora el test lo demuestra).
func TestServicesDestructiveTapNeedsTypedConfirm(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	spy := &spyRunner{}
	app := New(a, Deps{
		Tree:     "/abs",
		Services: usecase.Services{Runner: spy, Locker: stubLockerNil{}},
	})
	defer app.Quit()
	app.selected = "demo"
	app.svcs.render([]usecase.Service{{
		Repo:    "svc-go",
		Actions: []domain.Receta{{Name: "status"}, {Name: "deploy"}, {Name: "off"}},
	}})
	var btns []*widget.Button
	for _, o := range app.svcs.box.Objects {
		findButtons(o, &btns)
	}
	var off, deploy *widget.Button
	for _, b := range btns {
		switch {
		case strings.HasSuffix(b.Text, "off"):
			off = b
			if !strings.HasPrefix(b.Text, "⚠") {
				t.Fatalf("destructiva sin prefijo ⚠: %q", b.Text)
			}
		case b.Text == "deploy":
			deploy = b
		}
	}
	if off == nil || deploy == nil {
		t.Fatalf("botones incompletos: %v", btns)
	}
	test.Tap(off)
	if spy.calls != 0 {
		t.Fatal("tap destructivo EJECUTÓ sin confirmación (regresión del accidente)")
	}
	test.Tap(deploy)
	if spy.count() != 0 {
		t.Fatal("tap mutación ejecutó sin diálogo de confirmación")
	}
	// lectura sí dispara directo
	var status *widget.Button
	for _, b := range btns {
		if b.Text == "status" {
			status = b
		}
	}
	if status == nil {
		t.Fatal("falta botón status")
	}
	test.Tap(status)
	deadline := time.Now().Add(3 * time.Second)
	for spy.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if spy.count() == 0 {
		t.Fatal("lectura no ejecutó directa (botón muerto)")
	}
}

type stubLockerNil struct{}

func (stubLockerNil) Read(ctx context.Context, metaDir, repo string) (domain.Lock, error) {
	return domain.Lock{}, nil
}
