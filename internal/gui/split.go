package gui

import (
	"math"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/services"
)

// splitSash is the width of the sash, which a pointer grabs.
const splitSash = 9.0

// splitView is two panes side by side with a sash between them (docs/SPEC.md §16.1, D44): the
// pane named by fixedRight (the right one when true, else the left) is as wide as width says,
// within its bounds and the room the other pane needs; dragging the sash changes it, and a
// double click gives it initial again. The width is the caller's to keep: onWidth tells it the
// new one.
type splitView struct {
	m.StatelessWidget
	left, right m.Widget
	fixedRight  bool
	// width is the fixed pane's width, initial its first; minFixed and minOther bound them.
	width, initial, minFixed, minOther float64
	onWidth                            func(width float64)
}

// Build builds the panes and the sash.
func (v *splitView) Build(bc m.BuildContext) m.Widget {
	return m.NewLayoutBuilder(func(bc m.BuildContext, c m.BoxConstraints) m.Widget {
		room := c.MaxWidth - splitSash
		width := clampWidth(v.width, v.minFixed, room-v.minOther)
		t := m.ThemeOf(bc)
		sash := m.NewMouseRegion(
			m.NewGestureDetector(
				m.NewSizedBox(m.NewCenter(m.NewSizedBox(m.NewColoredBox(t.ColorScheme.OutlineVariant(), nil), m.SizedBoxOpts{Width: m.Some(1.0), Height: m.Some(math.Inf(1))})),
					m.SizedBoxOpts{Width: m.Some(splitSash)}),
				m.GestureDetectorOpts{
					OnHorizontalDragUpdate: func(d m.DragUpdateDetails) {
						dx := d.Delta.Dx
						if v.fixedRight {
							dx = -dx
						}
						v.onWidth(clampWidth(width+dx, v.minFixed, room-v.minOther))
					},
					OnDoubleTap: func() { v.onWidth(v.initial) },
					// The whole sash takes the pointer, not only its line.
					Behavior: m.HitTestBehaviorOpaque,
				}),
			m.MouseRegionOpts{Key: m.NewValueKey("sash"), Cursor: services.SystemMouseCursors.ResizeLeftRight, HoldCursorWhilePressed: true})
		fixed := func(w m.Widget) m.Widget { return m.NewSizedBox(w, m.SizedBoxOpts{Width: m.Some(width)}) }
		if v.fixedRight {
			return m.NewRow([]m.Widget{m.NewExpanded(v.left), sash, fixed(v.right)}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
		}
		return m.NewRow([]m.Widget{fixed(v.left), sash, m.NewExpanded(v.right)}, m.RowOpts{CrossAxisAlignment: m.CrossAxisAlignmentStretch})
	})
}

// clampWidth keeps width between least and most; least wins when they cross.
func clampWidth(width, least, most float64) float64 {
	return max(least, min(width, most))
}
