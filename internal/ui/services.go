package ui

import (
	"context"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// servicesPanel: repos afiliados con acciones DECLARADAS (dump derivado del
// justfile del repo). Badge de lock: vivo-ajeno => "EXTERNO NO TOCAR" y
// botones deshabilitados (decisión del dueño); stale => "reciclado".
type servicesPanel struct {
	app  *App
	box  *fyne.Container // filas reconstruidas en render
	out  *widget.TextGrid
	svcs []usecase.Service
}

func newServicesPanel(a *App) *servicesPanel {
	return &servicesPanel{app: a, box: container.NewVBox(widget.NewLabel("sin datos")), out: widget.NewTextGrid()}
}

func (p *servicesPanel) content() fyne.CanvasObject {
	p.box.Objects = []fyne.CanvasObject{widget.NewLabel("sin datos: selecciona proyecto y pulsa Refrescar")}
	return container.NewBorder(nil,
		widget.NewForm(widget.NewFormItem("salida de acción", scrollOf(p.out))),
		nil, nil, container.NewScroll(p.box))
}

// render reconstruye filas (2-4 repos: sin虚拟化 necesaria; la lista es
// por contrato, no por inventario).
func (p *servicesPanel) render(svcs []usecase.Service) {
	p.svcs = svcs
	rows := make([]fyne.CanvasObject, 0, len(svcs)+1)
	if len(svcs) == 0 {
		rows = append(rows, widget.NewLabel("no hay repos afiliados descubiertos"))
		p.box.Objects = rows
		return
	}
	for _, s := range svcs {
		badge := widget.NewLabel("libre")
		btns := make([]fyne.CanvasObject, 0, len(s.Actions))
		external := s.Lock.Present && s.Lock.Alive
		if external {
			badge.SetText("EXTERNO NO TOCAR (pid " + itoa(s.Lock.Pid) + " · " + s.Lock.StartedBy + ")")
			badge.Importance = widget.DangerImportance
		} else if s.Lock.Present {
			badge.SetText("lock reciclado (stale)")
			badge.Importance = widget.WarningImportance
		}
		for _, act := range s.Actions {
			btn := widget.NewButton(act.Name, nil)
			btn.Disable() // hasta confirmar el dispatch abajo
			name := act.Name
			btn = newActionButton(btn, s, name, p)
			if external {
				btn.Disable() // ley del dueño: cero acción sobre externo
			} else {
				btn.Enable()
			}
			btns = append(btns, btn)
		}
		row := container.NewBorder(nil, nil, widget.NewLabel(s.Repo), container.NewHBox(badge),
			container.NewHBox(btns...))
		rows = append(rows, row)
	}
	p.box.Objects = rows
	p.box.Refresh()
}

// newActionButton conecta la accion al usecase (sin logica de permisos aqui:
// RunServiceAction revalida que este declarada).
func newActionButton(b *widget.Button, s usecase.Service, action string, p *servicesPanel) *widget.Button {
	b.OnTapped = func() {
		go func() {
			res, err := p.app.deps.Services.RunServiceAction(context.Background(),
				p.app.deps.Tree, p.app.selected, s, action, nil)
			text := "$ just -f " + s.Repo + "/justfile " + action +
				"  → rc=" + itoa(res.Rc)
			if err != nil {
				text += " err=" + err.Error()
			}
			body := res.Stdout
			if body == "" {
				body = res.Stderr
			}
			fyne.Do(func() {
				tintGrid(p.out, p.app.toks, text+"\n"+body)
				p.app.refreshNow() // el efecto sobre el cluster es inmediato
			})
		}()
	}
	return b
}
