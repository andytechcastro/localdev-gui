//go:build linux

package ui

import (
	"os"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/usecase"
)

// El test driver de Fyne ejercita la UI SIN display (E1): render del
// árbol, badge externo, palette filtrada y validaciones de form.

func TestNewProjectRegex(t *testing.T) {
	ok := []string{"demo", "a-b", "mi-proyecto-99", "ab"}
	bad := []string{"A", "a", "x'; touch /tmp/pwn-s4; #", "1abc", "con_underscore", "$(id)", "-dash", "nada-mas-largo-que-veinte-caracteres"}
	for _, s := range ok {
		if !nameRE.MatchString(s) {
			t.Fatalf("%q debía ser válido (new-project.sh:5)", s)
		}
	}
	for _, s := range bad {
		if nameRE.MatchString(s) {
			t.Fatalf("%q debía ser rechazado", s)
		}
	}
	if _, err := os.Stat("/tmp/pwn-s4"); err == nil {
		t.Fatal("/tmp/pwn-s4 existe")
	}
}

func TestDashboardRenderTree(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	st := usecase.ClusterStatus{Cluster: "demo-dev", Ctx: "k3d-demo-dev", Rc: 0,
		Nodes: []string{"k3d-demo-dev-server-0 Ready v1.35.11+k3s1"},
		Apps:  []string{"deployment.apps/svc-go 1/1 1 1 14h"},
		Deps:  []string{"pod/mysql 1/1 Running"}}
	app := New(a, Deps{Tree: "/abs"})
	defer app.Quit()
	app.dash.render(st, nil)
	got := app.dash.body.Text()
	for _, want := range []string{"demo-dev", "svc-go", "mysql"} {
		if !strings.Contains(got, want) {
			t.Fatalf("dashboard sin %q:\n%s", want, got)
		}
	}
	if r, tot := st.Ready(); r != 1 || tot != 1 {
		t.Fatalf("Ready=%d/%d want 1/1", r, tot)
	}
}

func TestServicesBadgeExterno(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	app := New(a, Deps{Tree: "/abs"})
	defer app.Quit()
	app.svcs.render([]usecase.Service{
		{Repo: "svc-go", Actions: []domain.Receta{{Name: "off"}}, Lock: domain.Lock{Present: true, Alive: true, Pid: 111, StartedBy: "term@host"}},
		{Repo: "svc-node", Lock: domain.Lock{Present: true, Alive: false, Pid: 222}},
		{Repo: "svc-libre"},
	})
	var texts []string
	for _, o := range app.svcs.box.Objects {
		collectLabels(o, &texts)
	}
	joined := strings.Join(texts, "|")
	if !strings.Contains(joined, "EXTERNO NO TOCAR") {
		t.Fatalf("badge externo ausente: %v", texts)
	}
	if !strings.Contains(joined, "reciclado") {
		t.Fatalf("badge stale ausente: %v", texts)
	}
	// acción sobre externo: el botón de svc-go debe estar DESHABILITADO
	for _, row := range app.svcs.box.Objects {
		var btns []*widget.Button
		walk(row, func(b *widget.Button) { btns = append(btns, b) })
		for _, b := range btns {
			if strings.HasSuffix(b.Text, "off") && !b.Disabled() {
				t.Fatal("botón de acción HABILITADO sobre repo externo (viola 'no tocar')")
			}
		}
	}
}

func TestPaletteBindingNoVacia(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	app := New(a, Deps{Tree: "/abs"})
	defer app.Quit()
	if app.win.Content() == nil || app.forms == nil {
		t.Fatal("árbol de ventana sin construir")
	}
	// destructivos como botones separados y nombrados (confirm textual via
	// confirmDestructive — diálogo, probado a nivel usecase en S3)
	for _, b := range []*widget.Button{app.forms.btnNew, app.forms.btnUp, app.forms.btnPurge, app.forms.btnReset, app.forms.btnDown, app.forms.btnUpClus} {
		if b == nil || b.Text == "" {
			t.Fatal("botón de forms sin crear")
		}
	}
	if !strings.HasPrefix(app.forms.btnPurge.Text, "⚠") || !strings.HasPrefix(app.forms.btnReset.Text, "⚠") || !strings.HasPrefix(app.forms.btnDown.Text, "⚠") {
		t.Fatal("nombres de destructivos incorrectos")
	}
}

func collectLabels(o fyne.CanvasObject, out *[]string) {
	switch v := o.(type) {
	case *widget.Label:
		*out = append(*out, v.Text)
	case *fyne.Container:
		for _, c := range v.Objects {
			collectLabels(c, out)
		}
	}
}

func walk(o fyne.CanvasObject, fn func(*widget.Button)) {
	switch v := o.(type) {
	case *widget.Button:
		fn(v)
	case *fyne.Container:
		for _, c := range v.Objects {
			walk(c, fn)
		}
	}
}

func walkContainer(o fyne.CanvasObject, fn func(*widget.Button)) { walk(o, fn) }
