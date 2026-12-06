// Package ui: capa Fyne DELGADA. Ninguna regla de negocio vive aquí:
// todo entra y sale por internal/usecase + internal/port (ley S4).
package ui

import (
	"context"

	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/usecase"
)

// Deps es el wiring inyectado desde cmd (composition root).
type Deps struct {
	Tree     string
	Snapshot usecase.Snapshot
	Actions  *usecase.Actions
	Services usecase.Services
	Streams  *usecase.Streams
	Palette  usecase.Palette
}

// App mantiene el estado visual mínimo. selected/cancel controlan cargas.
type App struct {
	deps  Deps
	win   fyne.Window
	app   fyne.App
	tabs  *container.AppTabs
	projW *widget.Select

	ctx      context.Context
	cancel   context.CancelFunc
	selected string

	dash    *dashboard
	svcs    *servicesPanel
	logs    *logsPanel
	console *consolesPanel
	forms   *formsPanel

	statusW  *widget.Label
	readyW   *widget.Label
	projects []domain.Proyecto
	toks     Tokens
}

// New construye la ventana principal (sin Show: testeable con fyne/test).
func New(a fyne.App, d Deps) *App {
	app := &App{deps: d, app: a}
	app.toks = tokensB
	app.ctx, app.cancel = context.WithCancel(context.Background())
	app.win = a.NewWindow("localdev")
	// D1/S4c: default grande (1560×960; 1100 cortaba TextGrid+botones) y
	// persistencia de TAMAÑO vía Preferences (API real: Float/SetFloat — el
	// memo decía GetFloat, no existe). POSICIÓN: no hay API pública en
	// v2.8.3 (Window no tiene Position/SetRect, verificado) → la pone el WM.
	prefs := a.Preferences()
	wW, wH := float32(1560), float32(960)
	if v := prefs.Float("win.w"); v > 400 {
		wW, wH = float32(v), float32(prefs.Float("win.h"))
	}
	app.win.Resize(fyne.NewSize(wW, wH))
	app.win.SetOnClosed(func() {
		sz := app.win.Canvas().Size()
		app.app.Preferences().SetFloat("win.w", float64(sz.Width))
		app.app.Preferences().SetFloat("win.h", float64(sz.Height))
	})

	app.projW = widget.NewSelect(nil, func(p string) {
		app.selected = p
		app.refreshNow()
	})
	app.statusW = widget.NewLabel("sin datos")
	app.statusW.Importance = widget.HighImportance
	app.readyW = widget.NewLabel("")

	app.dash = newDashboard(app)
	app.svcs = newServicesPanel(app)
	app.logs = newLogsPanel(app)
	app.console = newConsolesPanel(app)
	app.forms = newFormsPanel(app)

	header := container.NewBorder(nil, nil,
		container.NewHBox(widget.NewLabel("proyecto:"), app.projW),
		container.NewHBox(widget.NewButton("Refrescar", app.refreshNow)),
		nil)
	app.tabs = container.NewAppTabs(
		container.NewTabItem("Dashboard", app.dash.content()),
		container.NewTabItem("Servicios", app.svcs.content()),
		container.NewTabItem("Logs", app.logs.content()),
		container.NewTabItem("Consolas/Visores", app.console.content()),
		container.NewTabItem("Proyecto", app.forms.content()),
	)
	app.tabs.SetTabLocation(container.TabLocationTop)
	app.logs.startRenderLoop()
	app.win.SetContent(container.NewBorder(
		container.NewVBox(header, container.NewHBox(app.statusW, app.readyW)), nil, nil, nil, app.tabs))
	return app
}

// OpenTab navega a una pestaña por nombre al arrancar (flag de CLI -tab;
// solo conveniencia de arranque/evidencia, cero lógica de negocio).
func (a *App) OpenTab(name string) {
	for _, it := range a.tabs.Items {
		if it.Text == name {
			a.tabs.Select(it)
			return
		}
	}
}

// Window expone la ventana para el main y para fyne.io/fyne/v2/test.
func (a *App) Window() fyne.Window { return a.win }

// LoadProjects: P0 (S4b) — NUNCA bloquear la bomba de frames: el probe
// (stdcli.Runner) corre en goroutine y toda mutación de widgets entra por
// fyne.Do (regla de concurrencia Fyne 2.6+). Antes era síncrono antes de
// ShowAndRun: ventana ANR/negra (capturas inválidas de S4, md5 idéntico).
func (a *App) LoadProjects() {
	a.setStatus("cargando proyectos…", domain.NoData)
	go func() {
		c, err := a.deps.Snapshot.Probe.Probe(a.ctx, a.deps.Tree)
		if err != nil {
			fyne.Do(func() { a.setStatus("FALLO contract: "+err.Error(), domain.Fail) })
			return
		}
		names := make([]string, 0, len(c.Projects))
		for _, p := range c.Projects {
			names = append(names, p.Name)
		}
		fyne.Do(func() {
			a.projects = c.Projects
			a.projW.SetOptions(names)
			if a.selected == "" && len(names) > 0 {
				a.selected = names[0]
				a.projW.SetSelected(a.selected)
			}
			a.refreshNow()
		})
	}()
}

// refreshNow corre los usecases fuera del hilo UI y publica con fyne.Do.
func (a *App) refreshNow() {
	if a.selected == "" || a.deps.Snapshot.Runner == nil || a.deps.Snapshot.Probe == nil {
		return
	}
	proj := a.selected
	go func() {
		st, err := a.deps.Snapshot.Status(a.ctx, a.deps.Tree, proj)
		out, verdict, warns, derr := a.deps.Snapshot.Doctor(a.ctx, a.deps.Tree, proj)
		svcs, serr := a.deps.Services.Discover(a.ctx, a.deps.Tree, proj)
		fyne.Do(func() {
			if derr == nil {
				// D3/S4c: la barra conserva SOLO el veredicto corto; el
				// detalle va formateado al Card Doctor del dashboard.
				a.setStatus(proj+" · doctor "+verdict.String()+shortSuffix(verdict, warns), verdict)
				a.dash.renderDoctor(out, verdict, warns)
			} else {
				a.setStatus("doctor err: "+derr.Error(), domain.Fail)
			}
			if err == nil && st.Rc == 0 {
				r, t := st.Ready()
				a.readyW.SetText("apps " + itoa(r) + "/" + itoa(t))
			} else if err != nil {
				a.readyW.SetText("status err")
			}
			a.dash.render(st, err)
			if serr == nil {
				a.logs.setRepos(svcs)
			}
			if serr == nil {
				a.svcs.render(svcs)
			}
		})
	}()
}

func (a *App) setStatus(s string, v domain.Verdict) {
	// barra de estado: icono + texto SIEMPRE (nunca color a solas, S4b-5)
	icon := "○"
	switch v {
	case domain.OK:
		icon = "●"
	case domain.Warn:
		icon = "▲"
	case domain.Fail:
		icon = "■"
	}
	a.statusW.SetText(icon + " " + s)
	switch v {
	case domain.OK:
		a.statusW.Importance = widget.SuccessImportance
	case domain.Warn:
		a.statusW.Importance = widget.WarningImportance
	case domain.Fail:
		a.statusW.Importance = widget.DangerImportance
	}
}

// Quit limpia goroutines; Stop de streams lo hace cada panel.
func (a *App) Quit() {
	if a.cancel != nil {
		a.cancel()
	}
}

func shortSuffix(v domain.Verdict, warns int) string {
	if warns > 0 && v != domain.Fail {
		return " · " + itoa(warns) + " aviso(s)"
	}
	if warns > 0 {
		return " · " + itoa(warns) + " aviso(s)"
	}
	return ""
}

func itoa(i int) string { return strconv.Itoa(i) }
