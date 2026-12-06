package ui

import (
	"context"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// servicesPanel: repos afiliados. S4c: la fila de cada repo separa las
// clases que emite el DOMINIO (usecase.Classify):
//   - lectura  → botón plano LowImportance, ejecución directa;
//   - mutación → NewPadded + simpleConfirm (dialog nominal);
//   - destructiva (o DESCONOCIDA = destructiva, ruling C.1-ii) → franja
//     INFERIOR separada por Separator, prefijo "⚠ ", icono delete,
//     DangerImportance y typedConfirm (escribir el nombre).
// Lock vivo-ajeno: cero acciones (badge "EXTERNO NO TOCAR", dueño).

type servicesPanel struct {
	app  *App
	box  *fyne.Container
	out  *widget.TextGrid
	svcs []usecase.Service
}

func newServicesPanel(a *App) *servicesPanel {
	return &servicesPanel{app: a, box: container.NewVBox(widget.NewLabel("sin datos")), out: widget.NewTextGrid()}
}

func (p *servicesPanel) content() fyne.CanvasObject {
	return container.NewBorder(nil,
		widget.NewForm(widget.NewFormItem("salida de acción", scrollOf(p.out))),
		nil, nil, container.NewScroll(p.box))
}

func (p *servicesPanel) render(svcs []usecase.Service) {
	p.svcs = svcs
	rows := make([]fyne.CanvasObject, 0, len(svcs)+1)
	if len(svcs) == 0 {
		rows = append(rows, widget.NewLabel("no hay repos afiliados descubiertos"))
		p.box.Objects = rows
		return
	}
	for _, s := range svcs {
		rows = append(rows, p.rowFor(s))
	}
	p.box.Objects = rows
	p.box.Refresh()
}

func (p *servicesPanel) rowFor(s usecase.Service) fyne.CanvasObject {
	badge := widget.NewLabel("libre")
	external := s.Lock.Present && s.Lock.Alive
	if external {
		badge.SetText("EXTERNO NO TOCAR (pid " + itoa(s.Lock.Pid) + " · " + s.Lock.StartedBy + ")")
		badge.Importance = widget.DangerImportance
	} else if s.Lock.Present {
		badge.SetText("lock reciclado (stale)")
		badge.Importance = widget.WarningImportance
	}
	var primary, destr []fyne.CanvasObject
	for _, act := range s.Actions {
		switch usecase.Classify(act.Name) {
		case usecase.ClassRead:
			b := widget.NewButton(act.Name, nil)
			b.Importance = widget.LowImportance
			b.OnTapped = func() { p.run(s, act.Name, "") }
			primary = append(primary, container.NewPadded(b))
		case usecase.ClassMutate:
			b := widget.NewButtonWithIcon(act.Name, theme.MediaPlayIcon(), nil)
			b.Importance = widget.MediumImportance
			b.OnTapped = func() { p.app.simpleConfirm(s.Repo+"/"+act.Name, func() { p.run(s, act.Name, "") }) }
			primary = append(primary, container.NewPadded(b))
		default: // ClassDestructive — incluida la no listada (fail-safe)
			b := widget.NewButtonWithIcon("⚠ "+act.Name, theme.DeleteIcon(), nil)
			b.Importance = widget.DangerImportance
			b.OnTapped = func() {
				p.app.typedConfirm(act.Name, p.app.selected, func() {
					p.run(s, act.Name, p.app.selected)
				})
			}
			destr = append(destr, container.NewPadded(b))
		}
	}
	if external {
		for _, row := range [][]fyne.CanvasObject{primary, destr} {
			for _, o := range row {
				if btn := firstButton(o); btn != nil {
					btn.Disable()
				}
			}
		}
	}
	center := container.NewHBox(primary...)
	body := container.NewBorder(nil,
		container.NewVBox(widget.NewSeparator(), container.NewHBox(destr...)),
		nil, nil, center)
	top := container.NewBorder(nil, nil, widget.NewLabel(s.Repo), badge, nil)
	return container.NewPadded(container.NewBorder(top, nil, nil, nil, body))
}

// firstButton saca el botón del NewPadded (contenedor de un hijo).
func firstButton(o fyne.CanvasObject) *widget.Button {
	if c, ok := o.(*fyne.Container); ok && len(c.Objects) > 0 {
		if b, ok := c.Objects[0].(*widget.Button); ok {
			return b
		}
	}
	if b, ok := o.(*widget.Button); ok {
		return b
	}
	return nil
}

// run: siempre por el usecase (allà el guard de dominio RE-valida: un
// RunServiceAction destructivo sin token muere ANTES de argv, aunque este
// caller se salte todos los diálogos — test permanente S4c).
func (p *servicesPanel) run(s usecase.Service, action, confirm string) {
	go func() {
		res, err := p.app.deps.Services.RunServiceAction(context.Background(),
			p.app.deps.Tree, p.app.selected, s, action, nil, confirm)
		var b strings.Builder
		b.WriteString("$ just -f " + s.Repo + "/justfile " + action)
		b.WriteString("  → rc=" + itoa(res.Rc))
		if err != nil {
			b.WriteString(" err=" + err.Error())
		}
		body := res.Stdout
		if body == "" {
			body = res.Stderr
		}
		text := b.String() + "\n" + body
		fyne.Do(func() {
			tintGrid(p.out, p.app.toks, text)
			if err == nil && res.Rc == 0 {
				p.app.refreshNow()
			}
		})
	}()
}
