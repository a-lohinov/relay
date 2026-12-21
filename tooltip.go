package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tooltipMotion is the coming and going of what is raised.
var tooltipMotion = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}

// tooltipStyle is the look of tooltips, 28 high: a small raised surface in
// the window's appearance, light in light windows and dark in dark ones.
// It is opaque over the translucent material too, for its text to read.
var tooltipStyle = s.Of(
	s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(5, 9, 5, 9), s.Radius(8),
	s.Background(raisedColor),
	s.BorderWidth(1), s.BorderColor(raisedBorder),
	s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.LightDark(s.RGBA(0, 0, 0, 0.1), s.RGBA(0, 0, 0, 0.45))}),
	s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(colorPrimary),
	ui.Animate(&ui.Transition{Animation: tooltipMotion, Opacity: true}),
	s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
)

// tooltip gives el a tooltip of text, and of the keys that do the same,
// dimmed after it, unless they are "".
func tooltip(el ui.Element, text func() string, keys string) {
	described := text
	if keys != "" {
		described = func() string { return text() + " (" + keys + ")" }
	}
	ui.TooltipBase(el, described, func(tip ui.Element) {
		tip.Style(tooltipStyle)
		ui.Text(text)
		if keys != "" {
			ui.Text(keys).Style(s.TextColor(colorTertiary))
		}
	})
}

// always returns a function returning text.
func always(text string) func() string { return func() string { return text } }
