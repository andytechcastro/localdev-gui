package ui

import (
	"image/color"
	"os"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// appTheme: variante oscura por tokens (S4b). Regla de oro: TODO caso no
// listado delega a theme.DefaultTheme() — los "marcos blancos" que vio
// frontend eran el tema claro cayéndose por identifiers inexistentes en
// 2.8.3 (medido: no existen ColorNamePanel ni SizeNameSelectableRadius;
// sí ColorNameInputBackground/HeaderBackground/Separator/Focus/Success/
// Warning/Error/Disabled y SizeNamePadding/SizeNameText/SizeNameInputRadius).
type Variant int

const (
	VariantB Variant = iota // azulado editor (default, recomendación memo)
	VariantA                // nuclear amarillo
	VariantC                // monocromo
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

var tokensA = Tokens{
	Base: hex("#0F0F11"), Surface: hex("#1A1A1E"), Elevated: hex("#232329"),
	Header: hex("#0A0A0C"), Separator: hex("#2C2C34"),
	Focus: hex("#FFD615"), TextHi: hex("#F2F2F5"), TextLo: hex("#9A9AA8"),
	Primary: hex("#FFD615"), OnPrimary: hex("#141400"),
	Ready: hex("#37C878"), Warning: hex("#FFB020"), Error: hex("#FF5C5C"),
	Externo: hex("#70707E"),
}

var tokensC = Tokens{
	Base: hex("#181818"), Surface: hex("#222222"), Elevated: hex("#2C2C2C"),
	Header: hex("#111111"), Separator: hex("#383838"),
	Focus: hex("#D8D8D8"), TextHi: hex("#EFEFEF"), TextLo: hex("#A0A0A0"),
	Primary: hex("#E4E4E4"), OnPrimary: hex("#101010"),
	Ready: hex("#B8E0C8"), Warning: hex("#E8D8A8"), Error: hex("#F0B8B8"),
	Externo: hex("#808080"),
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

// CurrentVariant: test-only por diseño documentado (S4b): el dueño elige
// A/B/C con los ojos usando LOCALDEV_GUI_THEME antes de fijar el default.
func CurrentVariant() Variant {
	switch os.Getenv("LOCALDEV_GUI_THEME") {
	case "a", "A":
		return VariantA
	case "c", "C":
		return VariantC
	default:
		return VariantB
	}
}

func tokensFor(v Variant) Tokens {
	switch v {
	case VariantA:
		return tokensA
	case VariantC:
		return tokensC
	default:
		return tokensB
	}
}

// NewTheme: Theme() de la app (oscura, variante activa).
func NewTheme(v Variant) fyne.Theme {
	base := theme.DefaultTheme()
	return &appTheme{toks: base, t: tokensFor(v)}
}
