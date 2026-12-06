package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// dashboard: cluster, gateway, nodos, deps, apps. Solo lecturas del
// ClusterStatus ya parseado; ninguna decisión aquí.
type dashboard struct {
	app   *App
	title *widget.Label
	body  *widget.TextGrid
}

func newDashboard(a *App) *dashboard {
	d := &dashboard{app: a, title: widget.NewLabel("selecciona un proyecto")}
	d.body = widget.NewTextGrid()
	return d
}

func (d *dashboard) content() fyne.CanvasObject {
	return container.NewBorder(d.title, nil, nil, nil, d.body)
}

// render pinta el estado. TextGrid = consola retained-barata ya medida en S2.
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
	if len(st.Unknown) > 0 {
		b.WriteString("(otras líneas: " + strings.Join(st.Unknown, " | ") + ")\n")
	}
	d.body.SetText(strings.TrimRight(b.String(), "\n"))
	tintGrid(d.body, d.app.toks, b.String())
	d.title.SetText("cluster=" + st.Cluster + " rc=" + itoa(st.Rc))
}
