package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Relay tells how things go in dots: a mark is three rows of three, and a bar
// has as many as fit, set more or less densely.

const (
	markSize  = 12
	markDot   = 3.2
	markPitch = 4.4
)

// markDots are the dots of the marks, row by row. Each mark is told by its
// shape too, not by its color alone.
var markDots = map[mark]string{
	markWorking: "xxxxxxxxx",
	markUnread:  ".x.x.x.x.",
	markBlocked: ".x.xxx...", // an arrow, to the user
	markFailed:  "x.x.x.x.x",
}

// markColor is the color of m, over the look lk.
func markColor(m mark, lk look) s.Color {
	switch m {
	case markUnread:
		return colorDone
	case markBlocked:
		return colorNeeds
	case markFailed:
		return colorFailed
	}
	return lk.primary
}

// drawMark draws m in r. A working one has a wave go through its dots, or has
// as many of them lit as percent tells, unless that is unknown.
func drawMark(p *ui.Painter, r ui.Rect, m mark, percent int, lk look) {
	ink := markColor(m, lk)
	moves := m == markWorking && !p.ReduceMotion()
	var t float32
	if moves {
		p.AnimationFrameRate(20)
		t = float32(p.Now().UnixMilli()%1200) / 1200
	}
	if m == markBlocked {
		r.Y += markPitch / 2 // it has two rows
	}
	for i, d := range markDots[m] {
		if d != 'x' {
			continue
		}
		col, row := i%3, i/3
		alpha := float32(1)
		if m == markWorking {
			// The light runs from the upper left corner to the lower right.
			wave := 0.5 + 0.5*sin(2*pi*(t-float32(col+row)*0.14))
			switch lit := percent * 9 / 100; {
			case percent == unknown && !moves:
				alpha = 0.55
			case percent == unknown:
				alpha = 0.18 + 0.82*wave*wave
			case i > lit:
				alpha = 0.18
			case i == lit && moves:
				alpha = 0.25 + 0.5*wave
			}
		}
		p.Fill(ui.Rect{X: r.X + float32(col)*markPitch, Y: r.Y + float32(row)*markPitch, W: markDot, H: markDot}, p.Theme().Resolve(ink).Alpha(alpha), 0.9)
	}
}

// The dots of a bar.
const (
	barDot   = 2
	barPitch = 3
)

// ditherOrder is the order that the dots of a tile of four by four light in,
// as a tone gets brighter (Bayer's matrix).
var ditherOrder = [16]float32{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

// drawBar draws a bar of dots in r, lit as far as share, from 0 to 1, tells,
// or a light that goes along it when share is negative. flows is whether what
// it shows goes on: its texture moves then.
func drawBar(p *ui.Painter, r ui.Rect, share float32, flows bool, ink, track s.Color) {
	cols, rows := int((r.W+barPitch-barDot)/barPitch), int((r.H+barPitch-barDot)/barPitch)
	flows = flows && !p.ReduceMotion()
	var t float32
	if flows {
		p.AnimationFrameRate(20)
		t = float32(p.Now().UnixMilli()%600_000) / 1000
	}
	ink = p.Theme().Resolve(ink)
	edge := int(share*float32(cols) + 0.5)
	if share > 0 {
		edge = max(edge, 1)
	}
	for col := range cols {
		for row := range rows {
			order := (ditherOrder[row%4*4+col%4] + 0.5) / 16
			var tone float32
			switch {
			case share < 0:
				// A light that goes from one end to the other.
				at := t * 0.55
				at = (at-float32(int(at)))*1.6 - 0.3
				off := (float32(col)/float32(cols) - at) / 0.16
				tone = exp(-off * off)
			case col >= edge:
			case col >= edge-2: // its end is sharp
				tone = 1
			default:
				tone = 0.7 + 0.3*sin(float32(col)*0.3+abs(float32(row)-float32(rows-1)/2)*0.8-t*2.4)
			}
			c := track
			if tone > order {
				c = ink.Alpha(0.55 + 0.45*tone)
			}
			p.Fill(ui.Rect{X: r.X + float32(col)*barPitch, Y: r.Y + float32(row)*barPitch, W: barDot, H: barDot}, c, 0.5)
		}
	}
}
