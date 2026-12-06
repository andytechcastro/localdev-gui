package ui

import (
	"context"
	"regexp"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// nameRE es LITERAL copiado de localdev bin/new-project.sh:5 (no se re-inventa).
var nameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,20}$`)

// formsPanel: ciclo de vida del proyecto. Destructivos exigen ESCRIBIR el
// nombre (no checkbox, A7). palette = solo recetas declaradas.
type formsPanel struct {
	app                                                              *App
	btnNew, btnUp, btnPurge, btnReset, btnDown, btnPal, btnUpCluster *widget.Button
	paletteLbl                                                       *widget.Label
	newName, upName                                                  *widget.Entry
	upMode                                                           *widget.Select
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
	f.paletteLbl = widget.NewLabel("")
	f.btnNew = widget.NewButton("new-project", func() {
		if !nameRE.MatchString(f.newName.Text) {
			f.toast("nombre rechaza la regex del estándar: " + f.newName.Text)
			return
		}
		f.run("new-project", []string{f.newName.Text}, "")
	})
	f.btnUp = widget.NewButton("upgrade-project", func() {
		f.run("upgrade-project", []string{f.upName.Text, f.upMode.Selected}, "")
	})
	f.btnPurge = widget.NewButton("PURGE", func() { f.confirmDestructive("purge") })
	f.btnReset = widget.NewButton("reset-db", func() { f.confirmDestructive("reset-db") })
	f.btnDown = widget.NewButton("down", func() { f.confirmDestructive("down") })
	f.btnPal = widget.NewButton("ver palette declarada", func() {
		es, err := f.app.deps.Palette.Build(context.Background(), f.app.deps.Tree)
		if err != nil {
			f.paletteLbl.SetText("err: " + err.Error())
			return
		}
		names := make([]string, 0, len(es))
		for _, e := range es {
			names = append(names, e.Name)
		}
		f.paletteLbl.SetText("palette (" + itoa(len(es)) + "): " + strings.Join(names, " "))
	})
	f.btnPurge.Importance = widget.DangerImportance
	f.btnReset.Importance = widget.DangerImportance
	f.btnDown.Importance = widget.DangerImportance
	return f
}

func (f *formsPanel) content() fyne.CanvasObject {
	destr := widget.NewLabel("purge / reset-db / down: piden escribir el nombre exacto del proyecto")
	destr.Importance = widget.DangerImportance
	// rejerarquía S4b: fila 1 ciclo de vida (up High / down confirm), fila 2
	// utilidades (Low), fila 3 destructivos duros separados (Danger).
	f.btnUpCluster = widget.NewButton("up", func() { f.confirmThen("up") })
	f.btnUpCluster.Importance = widget.HighImportance
	f.btnDown.Importance = widget.DangerImportance
	f.btnPurge.Importance = widget.DangerImportance
	f.btnReset.Importance = widget.DangerImportance
	f.btnNew.Importance = widget.LowImportance
	f.btnUp.Importance = widget.LowImportance
	f.btnPal.Importance = widget.LowImportance
	return container.NewVBox(
		container.NewHBox(f.btnUpCluster, f.btnDown),
		container.NewHBox(f.newName, f.btnNew, f.upName, f.upMode, f.btnUp, f.btnPal),
		container.NewHBox(f.btnPurge, f.btnReset),
		destr,
		f.paletteLbl,
	)
}

// confirmThen: dialog.NewConfirm para acciones de ciclo de vida NO
// destructivas-de-datos; los destructivos duros siguen con nombre escrito.
func (f *formsPanel) confirmThen(recipe string) {
	d := dialog.NewConfirm("localdev", "ejecutar "+recipe+" sobre el proyecto "+f.app.selected+"?", func(ok bool) {
		if ok {
			f.run(recipe, nil, "")
		}
	}, f.app.win)
	d.SetConfirmText(recipe)
	d.Show()
}

var errBadName = errString("nombre no cumple ^[a-z][a-z0-9-]{1,20}$ (new-project.sh:5)")

type errString string

func (e errString) Error() string { return string(e) }

// confirmDestructive: el usuario debe teclear el nombre del proyecto.
func (f *formsPanel) confirmDestructive(name string) {
	proj := f.app.selected
	entry := widget.NewEntry()
	entry.SetPlaceHolder(proj)
	d := dialog.NewForm("Confirmar "+name, "EJECUTAR", "Cancelar",
		[]*widget.FormItem{
			widget.NewFormItem("escribe el nombre del proyecto", entry),
		}, func(ok bool) {
			if !ok || entry.Text != proj {
				f.toast("confirmación fallida: se requería escribir «" + proj + "»")
				return
			}
			f.run(name, nil, proj)
		}, f.app.win)
	d.Show()
}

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
	dialog.ShowInformation("localdev", s, f.app.win)
}

func joinNames(ns []string) string {
	out := ""
	for i, n := range ns {
		if i > 0 {
			out += " "
		}
		out += n
	}
	return out
}
