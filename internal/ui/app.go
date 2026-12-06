// Package ui: capa Fyne DELGADA. Ninguna regla de negocio vive aquí:
// todo entra y sale por internal/usecase + internal/port (ley S4).
package ui

import (
	"context"
	"time"

	"strconv"
	"sync/atomic"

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
	autoW *widget.Check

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
	auto     atomic.Bool
	toks     Tokens
}

// New construye la ventana principal (sin Show: testeable con fyne/test).
func New(a fyne.App, d Deps) *App {
	app := &App{deps: d, app: a}
	app.toks = tokensFor(CurrentVariant())
	app.ctx, app.cancel = context.WithCancel(context.Background())
	app.win = a.NewWindow("localdev")
	app.win.Resize(fyne.NewSize(1100, 760))

	app.projW = widget.NewSelect(nil, func(p string) {
		app.selected = p
		app.refreshNow()
	})
	app.autoW = widget.NewCheck("auto (5 s)", func(on bool) {
		if on {
			go app.autoLoop()
		}
		app.auto.Store(on)
	})
	app.auto.Store(false)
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
		container.NewHBox(app.autoW, widget.NewButton("Refrescar", app.refreshNow)),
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

// autoLoop: suave por construction — 1 ciclo cada >=5 s, pausa por flag.
func (a *App) autoLoop() {
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tk.C:
			if a.auto.Load() && a.selected != "" {
				a.refreshNow()
			}
		}
	}
}

// refreshNow corre los usecases fuera del hilo UI y publica con fyne.Do.
func (a *App) refreshNow() {
	if a.selected == "" {
		return
	}
	proj := a.selected
	go func() {
		st, err := a.deps.Snapshot.Status(a.ctx, a.deps.Tree, proj)
		out, verdict, warns, derr := a.deps.Snapshot.Doctor(a.ctx, a.deps.Tree, proj)
		svcs, serr := a.deps.Services.Discover(a.ctx, a.deps.Tree, proj)
		fyne.Do(func() {
			if derr == nil {
				a.setStatus("doctor rc="+itoa(out.Rc)+" veredicto="+verdict.String()+
					suffix(warns), verdict)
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

func suffix(warns int) string {
	if warns > 0 {
		return " avisos=" + itoa(warns)
	}
	return ""
}

func itoa(i int) string { return strconv.Itoa(i) }
