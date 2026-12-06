package ui

import (
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Tema definitivo v0.1.0-gui (decisión del dueño, S6): variante B única.
// El switch LOCALDEV_GUI_THEME y los tokens A/C se ELIMINAN: eran andamio
// de elección visual ya ejercida; la estructura Tokens (12 constantes) se
// conserva porque re-derivar una variante nueva en v0.2 cuesta un struct,
// no una sesión de re-tematización.
type Variant int

const (
	VariantB Variant = iota // azulado editor (único tema, aceptado 2026-12-06)
)

// Tokens: las 12 constantes que definen una variante (cambiar de A/C es
// un commit de datos, no de código).
type Tokens struct {
	Base, Surface, Elevated, Header, Separator color.NRGBA
	Focus, TextHi, TextLo                      color.NRGBA
	Primary, OnPrimary, Ready, Warning         color.NRGBA
	Error, Externo                             color.NRGBA
}

func hex(s string) color.NRGBA {
	// s = "#RRGGBB"
	if len(s) != 7 || s[0] != '#' {
		return color.NRGBA{A: 0xFF}
	}
	nv := func(a, b int) uint8 {
		v, _ := strconv.ParseUint(s[a:b], 16, 8)
		return uint8(v)
	}
	return color.NRGBA{R: nv(1, 3), G: nv(3, 5), B: nv(5, 7), A: 0xFF}
}

var tokensB = Tokens{
	Base: hex("#202026"), Surface: hex("#2A2A32"), Elevated: hex("#34343E"),
	Header: hex("#1A1A20"), Separator: hex("#3F4150"),
	Focus: hex("#6EA8FF"), TextHi: hex("#E8EAF0"), TextLo: hex("#A6ADC0"),
	Primary: hex("#6EA8FF"), OnPrimary: hex("#0E1626"),
	Ready: hex("#3FBF7F"), Warning: hex("#E5B45C"), Error: hex("#FF7B72"),
	Externo: hex("#7D8BA6"),
}

func (t Tokens) forV(v fyne.ThemeColorName) (color.Color, bool) {
	switch v {
	case theme.ColorNameBackground:
		return t.Base, true
	case theme.ColorNameInputBackground, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return t.Surface, true
	case theme.ColorNameHeaderBackground:
		return t.Header, true
	case theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return t.Separator, true
	case theme.ColorNameFocus:
		return t.Focus, true
	case theme.ColorNameForeground:
		return t.TextHi, true
	case theme.ColorNamePlaceHolder, theme.ColorNameDisabled:
		return t.TextLo, true
	case theme.ColorNamePrimary:
		return t.Primary, true
	case theme.ColorNameSuccess:
		return t.Ready, true
	case theme.ColorNameWarning:
		return t.Warning, true
	case theme.ColorNameError:
		return t.Error, true
	}
	return nil, false
}

type appTheme struct {
	toks fyne.Theme
	t    Tokens
}

func (a *appTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if c, ok := a.t.forV(n); ok {
		return c
	}
	return a.toks.Color(n, v) // default: siempre el tema base, nunca cero
}

func (a *appTheme) Font(s fyne.TextStyle) fyne.Resource     { return a.toks.Font(s) } // mono embebido (DejaVu) incluido
func (a *appTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return a.toks.Icon(n) }
func (a *appTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNamePadding:
		return 8
	case theme.SizeNameText:
		return 14
	}
	return a.toks.Size(n)
}

// NewTheme: único tema (variante B, decisión del dueño S6). Regla de oro
// heredada de S4b: TODO caso no listado delega a theme.DefaultTheme() —
// los "marcos blancos" que reportó frontend eran el tema claro cayéndose
// por identifiers inexistentes en 2.8.3 (medido: no existen
// ColorNamePanel/SizeNameSelectableRadius; sí InputBackground/Header/
// Separator/Focus/Success/Warning/Error y SizeNamePadding/SizeNameText).
func NewTheme() fyne.Theme {
	return &appTheme{toks: theme.DefaultTheme(), t: tokensB}
}
