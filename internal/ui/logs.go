package ui

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

func scrollOf(o fyne.CanvasObject) fyne.CanvasObject { return container.NewScroll(o) }

// logsPanel: colas de `just logs <svc>` via usecase.Streams (ring 5000,
// max 4). Suscripcion perezosa: solo se encola lo que el usuario abre.
// Degradación v0.1 etiquetada: al EOF el stream NO se re-conecta solo —
// muestra "cerrado rc=N — Reintentar" (reconexión con backoff = v0.2,
// declarado en README 'que NO hace').
type logsPanel struct {
	app   *App
	sel   *widget.Select
	view  *widget.TextGrid
	info  *widget.Label
	retry *widget.Button
	cur   *usecase.Tail
	repos []string
}

func newLogsPanel(a *App) *logsPanel {
	p := &logsPanel{app: a, view: widget.NewTextGrid()}
	p.sel = widget.NewSelect(nil, nil)
	p.info = widget.NewLabel("0/" + itoa(usecase.MaxStreams) + " colas activas · sin stream")
	p.info.Importance = widget.HighImportance
	p.retry = widget.NewButton("Reintentar", func() { p.start() })
	p.retry.Hide()
	return p
}

func (p *logsPanel) content() fyne.CanvasObject {
	bar := container.NewHBox(widget.NewLabel("svc:"), p.sel,
		widget.NewButton("Seguir", func() { p.start() }),
		widget.NewButton("Parar", func() { p.stop() }),
		p.retry)
	return container.NewBorder(container.NewVBox(bar, p.info), nil, nil, nil, scrollOf(p.view))
}

// setRepos refresca las opciones desde el ultimo discovery (UI no descubre).
func (p *logsPanel) setRepos(svcs []usecase.Service) {
	p.repos = nil
	opts := make([]string, 0, len(svcs))
	for _, s := range svcs {
		opts = append(opts, s.Repo)
	}
	p.repos = opts
	p.sel.SetOptions(opts)
	if p.sel.Selected == "" && len(opts) > 0 {
		p.sel.SetSelected(opts[0])
	}
}

func (p *logsPanel) start() {
	repo := p.sel.Selected
	if repo == "" || p.app.selected == "" {
		return
	}
	t, err := p.app.deps.Streams.Tail(p.app.ctx, p.app.deps.Tree, p.app.selected, repo)
	if err != nil {
		fyne.Do(func() {
			p.info.SetText("no arrancada: " + err.Error())
			p.info.Importance = widget.WarningImportance
		})
		return
	}
	p.cur = t
	fyne.Do(func() {
		p.info.SetText("siguiendo " + repo)
		p.info.Importance = widget.SuccessImportance
		p.retry.Hide()
	})

	p.updateCounter()
}

// startRenderLoop: 3 Hz sobre la VENTANA del ring (Tail(150)), no por línea.
// Llamado una vez desde New().
func (p *logsPanel) startRenderLoop() {
	go func() {
		tk := time.NewTicker(300 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-p.app.ctx.Done():
				return
			case <-tk.C:
				t := p.cur
				if t == nil {
					continue
				}
				lines := strings.Join(t.R.Tail(150), "\n")
				ret, tot := t.Status()
				closed := t.Closed()
				n := len(p.app.deps.Streams.Active())
				fyne.Do(func() {
					tintGrid(p.view, p.app.toks, lines)
					p.info.SetText("retienes " + itoa(ret) + "/" + itoa(tot) +
						" líneas · " + itoa(n) + "/" + itoa(usecase.MaxStreams) + " colas")
					if closed {
						p.info.Importance = widget.WarningImportance
						p.retry.Show()
					}
				})
			}
		}
	}()
}

func (p *logsPanel) stop() {
	if p.app.selected != "" {
		_ = p.app.deps.Streams.Stop(p.app.ctx, p.app.selected, p.sel.Selected)
	}
	p.updateCounter()
}

func (p *logsPanel) updateCounter() {
	fyne.Do(func() {
		p.info.SetText(itoa(len(p.app.deps.Streams.Active())) + "/" + itoa(usecase.MaxStreams) + " colas activas")
	})
}
