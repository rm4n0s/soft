package gui

import (
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/ui"
)

// seedColor is the color the themes are made from: a teal, the color of Soft's logo.
var seedColor = ui.NewColor(0xFF00796B)

// theme returns Soft's Material 3 theme of a brightness.
func theme(brightness ui.Brightness) *m.ThemeData {
	return m.NewThemeData(m.ThemeDataOpts{
		UseMaterial3: m.Some(true),
		ColorScheme:  m.ColorSchemeFromSeed(seedColor, m.ColorSchemeFromSeedOpts{Brightness: brightness}),
	})
}
