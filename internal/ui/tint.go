package ui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// tintGrid pinta líneas ERROR/WARN/ready por ROW-style (widget.TextGridRow
// + CustomTextGridStyle), monospace vía TextStyle{Monospace:true}: la mono
// embebida de Fyne (DejaVuSansMono, theme/font) se activa sola. Entry no
// tiene knob de fuente por-widget en 2.8.3 (medido) — por eso la SALIDA es
// siempre TextGrid y la ENTRADA un Entry normal.
func tintGrid(g *widget.TextGrid, t Tokens, text string) {
	style := func(c color.Color) widget.TextGridStyle {
		return &widget.CustomTextGridStyle{
			TextStyle: fyne.TextStyle{Monospace: true},
			FGColor:   c,
		}
	}
	normal := style(t.TextLo)
	warn := style(t.Warning)
	errs := style(t.Error)
	ready := style(t.Ready)
	rows := strings.Split(strings.TrimRight(text, "\n"), "\n")
	out := make([]widget.TextGridRow, 0, len(rows))
	for _, r := range rows {
		lr := strings.ToLower(r)
		st := normal
		switch {
		case strings.Contains(lr, "error"), strings.Contains(lr, "fallo"):
			st = errs
		case strings.Contains(lr, "aviso"), strings.Contains(lr, "warn"):
			st = warn
		case strings.Contains(lr, "ready"), strings.Contains(lr, "accepted=true"),
			strings.Contains(lr, "resolved=true"):
			st = ready
		}
		cells := make([]widget.TextGridCell, 0, len(r))
		for _, ch := range r {
			cells = append(cells, widget.TextGridCell{Rune: ch})
		}
		out = append(out, widget.TextGridRow{Cells: cells, Style: st})
	}
	g.Rows = out
	g.Refresh()
}
