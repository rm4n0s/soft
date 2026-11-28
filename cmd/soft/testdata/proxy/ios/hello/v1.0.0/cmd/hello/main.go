// Command hello is a Glutter application that says it was installed by Soft.
package main

import (
	"log"

	m "github.com/rm4n0s/glutter/material"
)

func main() {
	err := m.RunApp(NewHello(), m.RunAppOpts{
		AppID:  "io.example.hello",
		Window: m.WindowConfig{Title: "Hello", Size: m.Size{Width: 480, Height: 640}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Hello is the application.
type Hello struct{ m.StatelessWidget }

// NewHello returns the application.
func NewHello() *Hello { return &Hello{} }

// Build draws a page that says hello.
func (h *Hello) Build(bc m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Hello",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.Teal.Primary)}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home: m.NewScaffold(m.ScaffoldOpts{
			AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Hello")}),
			Body: m.NewCenter(m.NewText("Installed by Soft on the iOS Simulator",
				m.TextOpts{Style: m.ThemeOf(bc).TextTheme.HeadlineSmall, TextAlign: m.TextAlignCenter})),
		}),
	})
}
