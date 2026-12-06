package ui

import (
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"localdev-gui/internal/usecase"
)

// confirm.go: LOS guards de confirmación viven aquí, alimentados por la
// clasificación del DOMINIO (S4c P0.1: forms y services consumen lo mismo;
// el accidente de demo-dev fue un botón de Servicios sin ninguna de las
// dos rutas). La UI no decide clases: usa usecase.Classify/NeedsTypedConfirm;
// aunque alguien llame el usecase sin pasar por aquí, el guard de dominio
// (ErrConfirmRequired) corta igual.

// typedConfirm: destructivos (y desconocidas por C.1-ii) exigen escribir el
// nombre exacto del proyecto antes de ejecutar.
func (a *App) typedConfirm(recipe, scope string, run func()) {
	proj := a.selected
	if a.deps.Actions != nil && scope != "" {
		proj = scope
	}
	entry := widget.NewEntry()
	entry.SetPlaceHolder(proj)
	d := dialog.NewForm("⚠ "+recipe+" — confirmación destructiva", "EJECUTAR", "Cancelar",
		[]*widget.FormItem{
			widget.NewFormItem("escribe el nombre del proyecto", entry),
		}, func(ok bool) {
			if !ok || entry.Text != proj {
				a.toast("confirmación fallida: se requería escribir «" + proj + "»")
				return
			}
			run()
		}, a.win)
	d.Show()
}

// simpleConfirm: mutación segura → un sí/no nominal (el botón confirma el
// texto de la acción; importance peligro solo para lo destructivo).
func (a *App) simpleConfirm(recipe string, run func()) {
	d := dialog.NewConfirm("localdev", "ejecutar "+recipe+" sobre "+a.selected+"?", func(ok bool) {
		if ok {
			run()
		}
	}, a.win)
	d.SetConfirmText(recipe)
	if usecase.Classify(recipe) == usecase.ClassDestructive {
		d.SetConfirmImportance(widget.DangerImportance)
	}
	d.Show()
}

// dispatch: único punto por donde un botón dispara una receta raíz.
func (a *App) dispatch(recipe string, args []string, run func()) {
	switch usecase.Classify(recipe) {
	case usecase.ClassDestructive:
		a.typedConfirm(recipe, "", run)
	case usecase.ClassMutate:
		a.simpleConfirm(recipe, run)
	default:
		run()
	}
}

// dialogShowInfo: toast único del paquete (dialog.ShowInformation envuelto
// para no repetir win por toda la UI).
func dialogShowInfo(a *App, s string) {
	dialog.ShowInformation("localdev", s, a.win)
}

// toast: aviso rápido al usuario desde cualquier panel.
func (a *App) toast(s string) { dialogShowInfo(a, s) }
