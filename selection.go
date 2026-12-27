package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// glassy is whether the interface is of glass, rather than flat: the user
// chooses in the settings, and macOS asks for less transparency or more
// contrast.
func (w *window) glassy() bool {
	return w.prefs.Get().InterfaceStyle == settings.InterfaceStyleGlass && !w.contrast.Get() && !w.c.Preferences().ReduceTransparency
}

// chosenView makes the pill behind the row of the tab shown, which slides
// there from the one shown before.
func (w *window) chosenView() {
	ui.DynamicOn(w.glassy, func(glassy bool) {
		draw := w.drawFlat
		if glassy {
			draw = drawGlass
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), ui.Animate(gliding)).Draw(draw)
	})
}

// pillRadius rounds the ends of a row's pill, and the corners of a taller
// one as much.
func pillRadius(r ui.Rect) float32 { return min(r.H/2, itemHeight/2) }

// drawFlat draws the pill as a flat surface with an outline, a little over
// the sidebar in light windows.
func (w *window) drawFlat(p *ui.Painter, r ui.Rect) {
	lk, radius := w.look(), pillRadius(r)
	if !p.Theme().Dark {
		p.Shadow(r, radius, 0, 1, 3, 0, s.RGBA(0, 0, 0, 0.07))
	}
	p.Fill(r, lk.chosen, radius)
	p.Border(r, lk.outline, 1, radius)
}

// drawGlass draws the pill as a drop of glass: clear, lit from above and
// below along its rim, dark where the rim turns away, and with a soft shadow.
func drawGlass(p *ui.Painter, r ui.Rect) {
	radius := pillRadius(r)
	white := func(a float32) s.Color { return s.RGBA(255, 255, 255, a) }
	black := func(a float32) s.Color { return s.RGBA(0, 0, 0, a) }
	body, sheen, rim := [2]s.Color{white(0.62), white(0.86)}, white(0.9), [3]s.Color{black(0.09), black(0.2), black(0.13)}
	shadow := black(0.09)
	if p.Theme().Dark {
		body, sheen, rim = [2]s.Color{white(0.11), white(0.07)}, white(0.07), [3]s.Color{white(0.24), white(0.05), white(0.32)}
		shadow = black(0.28)
	}
	p.Shadow(r, radius, 0, 3, 9, -1, shadow)
	p.FillGradient(r, ui.LinearGradient{From: body[0], To: body[1], Angle: 180}, radius)
	p.InsetShadow(r, radius, 0, 1, 3, 0, sheen)
	p.InsetShadow(r, radius, 0, -1, 4, 0, sheen)
	edge := outline(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, radius-0.5)
	p.StrokePathGradient(edge, 1, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: rim[0], At: 0}, {Color: rim[1], At: 0.45}, {Color: rim[1], At: 0.55}, {Color: rim[2], At: 1},
	}})
}

// outline is the path around r, its corners rounded by radius.
func outline(r ui.Rect, radius float32) *ui.Path {
	const round = 0.5523 // of a radius, for a curve to be near a quarter circle
	x0, y0, x1, y1, k := r.X, r.Y, r.X+r.W, r.Y+r.H, radius*(1-round)
	var p ui.Path
	return p.MoveTo(x0+radius, y0).
		LineTo(x1-radius, y0).CubeTo(x1-k, y0, x1, y0+k, x1, y0+radius).
		LineTo(x1, y1-radius).CubeTo(x1, y1-k, x1-k, y1, x1-radius, y1).
		LineTo(x0+radius, y1).CubeTo(x0+k, y1, x0, y1-k, x0, y1-radius).
		LineTo(x0, y0+radius).CubeTo(x0, y0+k, x0+k, y0, x0+radius, y0).Close()
}
