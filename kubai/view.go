// Package kubai has the line icons of Kubai Icons that Relay shows, with
// their motion (https://github.com/kubai087/kubai-icons, version 0.35.2, MIT).
//
// The library's own package for MyGo is for MyGo 0.8 and doesn't build with
// the version Relay has. So these are its files as they are, internal/flat and
// what Relay shows of line/icons_gen.go, with a view for this MyGo.
package kubai

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// frameTime is about how long a picture of a motion shows, in milliseconds.
const frameTime = 1000. / 60

// The icons take the color of the text around them: of what they are drawn in,
// only how opaque it is counts.
var ink = Paint{Ink: "#000000", Light: "#000000", Fill: "#000000", Badge: "#000000"}

// pictures are the frames drawn so far. A motion that plays again finds its
// own, and so does the text system, which keeps each as a mask.
var pictures = map[string]*ui.SVG{}

func (p *Player) picture(now time.Time) (*ui.SVG, bool) {
	if p.running {
		// The same few moments of the motion each time.
		step := p.s.span / max(1, float64(int(p.s.span/frameTime)))
		n := float64(int(float64(now.Sub(p.start))/float64(time.Millisecond)/step + 0.5))
		now = p.start.Add(time.Duration(n * step * float64(time.Millisecond)))
	}
	markup, more := p.Frame(now, ink)
	svg, ok := pictures[string(markup)]
	if !ok {
		svg = ui.MustParseSVG(markup)
		pictures[string(markup)] = svg
	}
	return svg, more
}

// SVG is the icon at rest.
func (d *Icon) SVG() *ui.SVG {
	var p Player
	p.Set(d, Outline, 0, false, true, time.Time{})
	svg, _ := p.picture(time.Time{})
	return svg
}

// View makes the icon, which plays its motion once as lit becomes true, or
// for as long as it is if the motion is one that repeats. Under Reduce Motion
// it is still.
func (d *Icon) View(lit func() bool) ui.Element {
	shown := ui.NewSignal(d.SVG())
	still := func() bool { return ui.Current().Preferences().ReduceMotion }
	on := false
	var p Player
	p.Set(d, Outline, 0, false, true, time.Time{})
	loop := ui.OnFrame(func(f ui.Frame) bool {
		p.Set(d, Outline, 0, on, false, f.Now)
		svg, more := p.picture(f.Now)
		shown.Set(svg)
		return more
	})
	loop.Stop()
	ui.Watch(lit, func(now, _ bool) {
		if on = now && !still(); on || p.on {
			loop.Start()
		}
	})
	return ui.Icon(shown)
}
