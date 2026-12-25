package ui

import "github.com/nullentropy/caution/internal/terminal/gfx"

var Theme = map[string]*gfx.Color{
	"bg":          hexP("#16181d"),
	"accent":      hexP("#4f8cff"),
	"ink":         hexP("#e8eaf0"),
	"inkDim":      hexP("#9aa3b2"),
	"inkFaint":    hexP("#6b7280"),
	"panel":       hexP("#262b33"),
	"panelAlt":    hexP("#20252c"),
	"panelInset":  hexP("#1b1f26"),
	"edge":        hexP("#3a4150"),
	"edgeSoft":    hexP("#333a46"),
	"titlebar":    hexP("#2e343e"),
	"control":     hexP("#2e343e"),
	"controlEdge": hexP("#4a5262"),
}

func hexP(s string) *gfx.Color {
	c := gfx.Hex(s)
	return &c
}

func Tok(name string) *gfx.Color { return Theme[name] }

func themeColor(hex string) gfx.Color {
	if !gfx.ValidHex(hex) {
		WarnOnce("malformed hex color", hex)
	}
	return gfx.Hex(hex)
}

func ApplyTheme(tokens map[string]string) {
	for k, v := range tokens {
		c := themeColor(v)
		if existing := Theme[k]; existing != nil {
			*existing = c
		} else {
			Theme[k] = &c
		}
	}
}
