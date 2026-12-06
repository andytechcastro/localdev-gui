// Command localdev-gui: composition root. Wiring únicamente — la lógica
// vive en internal/usecase, el acceso al mundo en internal/adapter.
package main

import (
	"flag"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2/app"

	"localdev-gui/internal/adapter/contract"
	"localdev-gui/internal/adapter/locker"
	"localdev-gui/internal/adapter/stdcli"
	"localdev-gui/internal/ui"
	"localdev-gui/internal/usecase"
)

func main() {
	tree := flag.String("tree", defaultTree(), "raíz absoluta del estándar localdev")
	tab := flag.String("tab", "", "pestaña inicial (Dashboard|Servicios|Logs|Consolas/Visores|Proyecto)")
	flag.Parse()
	abs, err := filepath.Abs(*tree)
	if err != nil {
		a := app.NewWithID("dev.localdev.gui")
		_ = a
		os.Stderr.WriteString("tree inválido: " + err.Error() + "\n")
		os.Exit(2)
	}

	r := stdcli.Runner{}
	sr := stdcli.StreamRunner{}
	probe := &contract.Probe{Runner: r}
	lk := locker.Locker{Runner: r}

	d := ui.Deps{
		Tree:     abs,
		Snapshot: usecase.Snapshot{Runner: r, Probe: probe, Locker: lk},
		Actions:  &usecase.Actions{Runner: r, Probe: probe, Tree: abs},
		Services: usecase.Services{Runner: r, Locker: lk},
		Streams:  &usecase.Streams{Runner: sr, Locker: lk},
		Palette:  usecase.Palette{Probe: probe},
	}
	a := app.NewWithID("dev.localdev.gui")
	a.Settings().SetTheme(ui.NewTheme())
	w := ui.New(a, d)
	if *tab != "" {
		w.OpenTab(*tab)
	}
	w.LoadProjects()
	w.Window().ShowAndRun()
}

func defaultTree() string {
	if v := os.Getenv("LOCALDEV_STANDARD"); v != "" {
		return v
	}
	return filepath.Join(os.Getenv("HOME"), "Proyectos", "DesarrolloDev", "localdev")
}
