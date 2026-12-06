package ui

import (
	"context"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// consolesPanel: caja de consulta v0.1 (SIN PTY, decisión dueño): mysql,
// redis y pubsub viajan como argv a las recetas declaradas; resultado en
// panel de solo lectura. GCS: sin receta en el estándar => NO disponible
// v0.1 (no se hace kubectl/port-forward por fuera del contrato).
type consolesPanel struct {
	app    *App
	q      *widget.Entry
	out    *widget.TextGrid
	status *widget.Label
}

func newConsolesPanel(a *App) *consolesPanel {
	c := &consolesPanel{app: a, out: widget.NewTextGrid()}
	c.q = widget.NewEntry()
	c.q.SetPlaceHolder("SELECT 1;  /  PING  /  list")
	c.status = widget.NewLabel("")
	return c
}

func (c *consolesPanel) content() fyne.CanvasObject {
	run := func(recipe string) {
		arg := strings.TrimSpace(c.q.Text)
		go func() {
			var out struct {
				Stdout, Stderr string
				Rc             int
			}
			res, err := c.app.deps.Actions.Run(context.Background(), c.app.selected, "root",
				recipe, argsFor(recipe, arg), "", false)
			text := "$ just " + recipe
			if arg != "" {
				text += " " + arg
			}
			text += "  → rc=" + itoa(res.Rc)
			if err != nil {
				text += "\n" + err.Error()
			} else if res.Stdout != "" {
				text += "\n" + res.Stdout
			} else {
				text += "\n" + res.Stderr
			}
			_ = out
			fyne.Do(func() { tintGrid(c.out, c.app.toks, strings.TrimSpace(text)) })
		}()
	}
	btns := container.NewHBox(
		widget.NewButton("mysql", func() { run("mysql") }),
		widget.NewButton("redis-cli", func() { run("redis-cli") }),
		widget.NewButton("pubsub", func() { run("pubsub") }),
	)
	top := container.NewBorder(nil, nil, widget.NewLabel("consulta:"), btns, c.q)
	note := widget.NewLabel("GCS: no hay receta en el estándar v0.1.4 → visor fuera de v0.1 (no se salta el contrato). " +
		"Drain pubsub: fuera (destructivo, v0.2).")
	note.Importance = widget.MediumImportance
	return container.NewBorder(container.NewVBox(top, c.status, note), nil, nil, nil, scrollOf(c.out))
}

// argsFor mapea la caja unica a la firma declarada de cada receta.
func argsFor(recipe, arg string) []string {
	switch recipe {
	case "mysql":
		if arg == "" {
			return nil // default SHOW DATABASES;
		}
		return []string{arg}
	case "redis-cli":
		if arg == "" {
			return []string{"PING"}
		}
		return strings.Fields(arg) // tokens sin metacarácteres: ValidateArgs corta
	case "pubsub":
		if arg == "" {
			return []string{"list"}
		}
		return strings.Fields(arg)
	}
	return nil
}
