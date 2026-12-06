package ui

import (
	"context"
	"regexp"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// nameRE es LITERAL copiado de localdev bin/new-project.sh:5 (no se re-inventa).
var nameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,20}$`)

// formsPanel: ciclo de vida del proyecto con el patrón visual S4c:
// lectura/mutación arriba, Card "Zona destructiva" ABJO separada (color +
// icono + ⚠ + agrupación + guard = 5 canales; el recorte S4c quitó el
// botón debug "ver palette" que fue trampa de confusión real).
type formsPanel struct {
	app                          *App
	btnNew, btnUp, btnPurge      *widget.Button
	btnReset, btnDown, btnUpClus *widget.Button
	newName, upName              *widget.Entry
	upMode                       *widget.Select
}

func newFormsPanel(a *App) *formsPanel {
	f := &formsPanel{app: a}
	f.newName = widget.NewEntry()
	f.newName.SetPlaceHolder("nombre (^[a-z][a-z0-9-]{1,20}$)")
	f.newName.Validator = func(s string) error {
		if !nameRE.MatchString(s) {
			return errBadName
		}
		return nil
	}
	f.upName = widget.NewEntry()
	f.upName.SetPlaceHolder("proyecto")
	f.upName.Validator = func(s string) error {
		if !usecase.ValidProjectName(s) {
			return errBadName
		}
		return nil
	}
	f.upMode = widget.NewSelect([]string{"--check", "--apply"}, nil)
	f.upMode.SetSelected("--check")

	f.btnNew = widget.NewButton("new-project", func() {
		if !nameRE.MatchString(f.newName.Text) {
			f.toast("nombre rechaza la regex del estándar: " + f.newName.Text)
			return
		}
		f.app.dispatch("new-project", nil, func() {
			f.run("new-project", []string{f.newName.Text}, "")
		})
	})
	f.btnUp = widget.NewButton("upgrade-project", func() {
		mode := f.upMode.Selected
		args := []string{f.upName.Text, mode}
		if mode == "--apply" { // se promueve a destructiva (dominio)
			f.app.typedConfirm("upgrade-project", f.upName.Text, func() {
				f.run("upgrade-project", args, f.upName.Text)
			})
			return
		}
		f.app.dispatch("upgrade-project", args, func() { f.run("upgrade-project", args, "") })
	})
	f.btnUpClus = widget.NewButton("up", func() {
		f.app.simpleConfirm("up", func() { f.run("up", nil, "") })
	})
	f.btnDown = widget.NewButton("⚠ down", func() {
		f.app.typedConfirm("down", "", func() { f.run("down", nil, f.app.selected) })
	})
	f.btnPurge = widget.NewButton("⚠ purge", func() {
		f.app.typedConfirm("purge", "", func() { f.run("purge", nil, f.app.selected) })
	})
	f.btnReset = widget.NewButton("⚠ reset-db", func() {
		f.app.typedConfirm("reset-db", "", func() { f.run("reset-db", nil, f.app.selected) })
	})
	f.btnPurge.Importance = widget.DangerImportance
	f.btnReset.Importance = widget.DangerImportance
	f.btnDown.Importance = widget.DangerImportance
	f.btnUpClus.Importance = widget.HighImportance
	f.btnNew.Importance = widget.LowImportance
	f.btnUp.Importance = widget.LowImportance
	return f
}

func (f *formsPanel) content() fyne.CanvasObject {
	vida := container.NewHBox(container.NewPadded(f.btnUpClus), container.NewPadded(f.btnDown))
	util := container.NewHBox(f.newName, container.NewPadded(f.btnNew),
		f.upName, f.upMode, container.NewPadded(f.btnUp))
	zone := widget.NewCard("Zona destructiva", "borran datos del proyecto; piden escribir el nombre exacto",
		container.NewHBox(container.NewPadded(f.btnPurge), container.NewPadded(f.btnReset)))
	return container.NewVBox(
		container.NewPadded(vida),
		container.NewPadded(util),
		container.NewPadded(zone),
	)
}

var errBadName = errString("nombre no cumple ^[a-z][a-z0-9-]{1,20}$ (new-project.sh:5)")

type errString string

func (e errString) Error() string { return string(e) }

func (f *formsPanel) run(recipe string, args []string, confirm string) {
	go func() {
		res, err := f.app.deps.Actions.Run(context.Background(), f.app.selected, "root", recipe, args, confirm, false)
		msg := recipe + " rc=" + itoa(res.Rc)
		if err != nil {
			msg += " · " + err.Error()
		}
		fyne.Do(func() { f.toast(msg) })
		if err == nil && res.Rc == 0 {
			f.app.refreshNow()
		}
	}()
}

func (f *formsPanel) toast(s string) {
	dialogShowInfo(f.app, s)
}
