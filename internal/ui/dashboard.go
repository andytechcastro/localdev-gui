package ui

import (
	"context"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
	"localdev-gui/internal/usecase"
)

// dashboard: cluster/gateway/nodos/deps/apps en un TextGrid CON scroll
// (D2/S4c: sin él, TextGrid clipea sin barra), hints accionables (D5: el
// estado que tenga receta de fix se renderiza como BOTÓN, no como palabra)
// y Card "Doctor" segmentada (D3: detalle legible, el banner solo grita el
// veredicto corto).
type dashboard struct {
	app      *App
	title    *widget.Label
	body     *widget.TextGrid
	hintsBox *fyne.Container
	docCard  *widget.Card
	docText  *widget.RichText
	docFull  string
}

func newDashboard(a *App) *dashboard {
	d := &dashboard{app: a, title: widget.NewLabel("selecciona un proyecto")}
	d.body = widget.NewTextGrid()
	d.hintsBox = container.NewVBox()
	d.docText = widget.NewRichText(&widget.TextSegment{Text: "doctor: sin datos"})
	det := widget.NewButtonWithIcon("ver detalle", theme.DocumentIcon(), func() {
		dialogShowInfo(d.app, d.docFull)
	})
	d.docCard = widget.NewCard("Doctor", "",
		container.NewBorder(nil, nil, d.docText, container.NewPadded(det), nil))
	return d
}

func (d *dashboard) content() fyne.CanvasObject {
	bottom := container.NewVBox(d.hintsBox, d.docCard)
	return container.NewBorder(d.title, bottom, nil, nil, container.NewScroll(d.body))
}

// render pinta el estado (una línea por fila; cero join "otras líneas").
func (d *dashboard) render(st usecase.ClusterStatus, err error) {
	if err != nil {
		d.title.SetText("status: " + err.Error())
		d.body.SetText("error")
		return
	}
	var b strings.Builder
	if st.Cluster != "" {
		b.WriteString("cluster " + st.Cluster + "  ctx " + st.Ctx + "\n")
	}
	if st.Gateway != "" || st.Registry != "" {
		b.WriteString("gateway " + st.Gateway + "   registry " + st.Registry + "\n")
	}
	b.WriteString("nodos:\n")
	for _, n := range st.Nodes {
		b.WriteString("  " + n + "\n")
	}
	b.WriteString("app (deployments):\n")
	for _, a := range st.Apps {
		b.WriteString("  " + a + "\n")
	}
	b.WriteString("deps:\n")
	for _, x := range st.Deps {
		b.WriteString("  " + x + "\n")
	}
	for _, u := range st.Unknown {
		b.WriteString(u + "\n")
	}
	tintGrid(d.body, d.app.toks, b.String())
	d.title.SetText("cluster=" + st.Cluster + " rc=" + itoa(st.Rc))

	// D5: hints accionables (p.ej. "demo-dev no existe: just up" → botón up)
	rows := make([]fyne.CanvasObject, 0, len(st.Hints))
	for _, h := range st.Hints {
		lbl := widget.NewLabel("⚠ " + h.Text)
		lbl.Importance = widget.WarningImportance
		btn := widget.NewButtonWithIcon("just "+h.Action, theme.MediaPlayIcon(), nil)
		btn.Importance = widget.HighImportance
		action := h.Action
		btn.OnTapped = func() {
			d.app.simpleConfirm(action, func() {
				go func() {
					res, err := d.app.deps.Actions.Run(context.Background(), d.app.selected, "root", action, nil, "", false)
					msg := action + " rc=" + itoa(res.Rc)
					if err != nil {
						msg += " · " + err.Error()
					}
					d.app.toast(msg)
					d.app.refreshNow()
				}()
			})
		}
		rows = append(rows, container.NewBorder(nil, nil, lbl, container.NewPadded(btn), nil))
	}
	d.hintsBox.Objects = rows
	d.hintsBox.Refresh()
}

// renderDoctor: detalle formateado y JERÁRQUICO (D3). FALLO arriba en rojo
// suave, AVISOS después en ámbar, el resto normal; sin grito total.
func (d *dashboard) renderDoctor(out port.Output, v domain.Verdict, warns int) {
	full := usecase.Clean(out.Stdout + "\n" + out.Stderr)
	full = strings.TrimSpace(full)
	d.docFull = full
	var fails, warnsL, rest []string
	for line := range strings.SplitSeq(full, "\n") {
		l := strings.TrimSpace(line)
		switch {
		case l == "":
		case strings.Contains(l, "FALLO"):
			fails = append(fails, l)
		case strings.Contains(l, "AVISO"):
			warnsL = append(warnsL, l)
		default:
			rest = append(rest, l)
		}
	}
	d.docCard.SetSubTitle(v.String() + func() string {
		if warns > 0 {
			return " · " + itoa(warns) + " aviso(s)"
		}
		return ""
	}())
	segs := []widget.RichTextSegment{}
	add := func(lines []string, cn fyne.ThemeColorName) {
		for _, l := range lines {
			segs = append(segs, &widget.TextSegment{Text: l,
				Style: widget.RichTextStyle{ColorName: cn}})
		}
	}
	if len(fails) > 0 {
		add(fails, theme.ColorNameError)
	}
	add(warnsL, theme.ColorNameWarning)
	if len(segs) == 0 && len(rest) > 0 {
		segs = append(segs, &widget.TextSegment{Text: rest[0],
			Style: widget.RichTextStyle{ColorName: theme.ColorNameSuccess}})
	}
	if len(segs) == 0 {
		segs = append(segs, &widget.TextSegment{Text: "doctor: sin hallazgos"})
	}
	if len(segs) > 6 {
		segs = segs[:6]
	}
	d.docCard.SetContent(container.NewBorder(nil, nil,
		widget.NewRichText(segs...),
		container.NewPadded(widget.NewButtonWithIcon("ver detalle", theme.DocumentIcon(), func() {
			dialogShowInfo(d.app, d.docFull)
		})), nil))
}
