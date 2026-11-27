package gui

import (
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/svg"
)

// programIcon draws a program's icon in a square of size: its SVG or PNG, as Glutter draws it,
// and a placeholder for a program without one or with one that cannot be drawn.
func programIcon(bc m.BuildContext, p listed, size float64) m.Widget {
	placeholder := func(bc m.BuildContext, _ error) m.Widget { return iconPlaceholder(bc, p, size) }
	var picture m.Widget
	switch {
	case p.icon == nil:
		return iconPlaceholder(bc, p, size)
	case p.icon.SVG:
		picture = svg.NewSvgPictureMemory(p.icon.Data, svg.SvgPictureOpts{
			Width: m.Some(size), Height: m.Some(size), Fit: m.BoxFitContain, ErrorBuilder: placeholder,
		})
	default:
		picture = m.NewImageMemory(p.icon.Data, m.ImageMemoryOpts{ImageOpts: m.ImageOpts{
			Width: m.Some(size), Height: m.Some(size), Fit: m.BoxFitContain, FilterQuality: m.FilterQualityMedium,
			ErrorBuilder: placeholder,
		}})
	}
	return m.NewSizedBox(picture, m.SizedBoxOpts{Width: m.Some(size), Height: m.Some(size)})
}

// iconPlaceholder stands for the icon of a program without one: a rounded square with the
// first letter of its name.
func iconPlaceholder(bc m.BuildContext, p listed, size float64) m.Widget {
	t := m.ThemeOf(bc)
	letter := "?"
	if name := []rune(safe(p.Name)); len(name) > 0 {
		letter = string(name[0])
	}
	if p.Desktop == nil {
		return m.NewContainer(m.NewIcon(m.Icons.Terminal(), m.IconOpts{Size: m.Some(size * 0.55), Color: m.Some(t.ColorScheme.OnSurfaceVariant())}),
			m.ContainerOpts{
				Width: m.Some(size), Height: m.Some(size), Alignment: m.AlignmentCenter,
				Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{
					Color:        m.Some(t.ColorScheme.SurfaceContainer()),
					BorderRadius: m.NewBorderRadiusCircular(size / 4),
				}),
			})
	}
	return m.NewContainer(m.NewText(letter, m.TextOpts{Style: t.TextTheme.TitleLarge.CopyWith(m.TextStyleOpts{Color: m.Some(t.ColorScheme.OnSecondaryContainer())})}),
		m.ContainerOpts{
			Width: m.Some(size), Height: m.Some(size), Alignment: m.AlignmentCenter,
			Decoration: m.NewBoxDecoration(m.BoxDecorationOpts{
				Color:        m.Some(t.ColorScheme.SecondaryContainer()),
				BorderRadius: m.NewBorderRadiusCircular(size / 4),
			}),
		})
}
