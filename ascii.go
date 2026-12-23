package main

import (
	"math"
	"slices"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The grid of the ASCII field, in DIPs.
const (
	cellWidth  = 5.5
	cellHeight = 11
	cellFont   = 9
	// alphaLevels is how many opacities the characters show in: those of a
	// row in the same one are painted together.
	alphaLevels = 24
)

// The characters of the field, from light to dense: those drifting behind,
// and those the word is made of.
var (
	driftRamp = []rune(" .·:-~=+*")
	wordRamp  = []rune(".:-=+*x%#@")
)

// wordMask is the coverage of RELAY in the system's bold monospaced font,
// cropped to its ink.
type wordMask struct {
	w, h int
	pix  []uint8
}

// word rasterizes the word once. Its first call must be outside a window's
// frame, as it draws one of its own.
var word = sync.OnceValue(func() *wordMask {
	const w, h = 960, 360
	img := ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center))
		ui.Text("RELAY").Style(s.Font("monospace"), s.FontSize(240), s.FontWeight(s.Bold), s.NoWrap(true), s.TextColor(s.RGB(255, 255, 255)))
	}, w, h, 1)
	alpha := func(x, y int) uint8 { return img.Pix[y*img.Stride+4*x+3] }
	x0, y0, x1, y1 := w, h, 0, 0
	for y := range h {
		for x := range w {
			if alpha(x, y) > 127 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1 <= x0 {
		return &wordMask{w: 4, h: 1, pix: make([]uint8, 4)}
	}
	m := &wordMask{w: x1 - x0, h: y1 - y0}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			m.pix = append(m.pix, alpha(x, y))
		}
	}
	return m
})

// height is how high the word is at width.
func (m *wordMask) height(width float32) float32 { return width * float32(m.h) / float32(m.w) }

// at returns the coverage at a point of the mask, 0 outside of it.
func (m *wordMask) at(x, y float32) float32 {
	if x < 0 || y < 0 || int(x) >= m.w || int(y) >= m.h {
		return 0
	}
	return float32(m.pix[int(y)*m.w+int(x)]) / 255
}

// cover returns the coverage of a cell of w×h around a point.
func (m *wordMask) cover(x, y, w, h float32) float32 {
	if x < -w || y < -h || x > float32(m.w)+w || y > float32(m.h)+h {
		return 0
	}
	var sum float32
	for _, dy := range [4]float32{-0.375, -0.125, 0.125, 0.375} {
		for _, dx := range [3]float32{-0.33, 0, 0.33} {
			sum += m.at(x+dx*w, y+dy*h)
		}
	}
	return sum / 12
}

// ripple is the wave of a click.
type ripple struct{ x, y, age float32 }

// asciiField is a field of characters that drift behind the word RELAY,
// made of them too. The pointer pushes the characters away and leaves a
// trail that fades, and a click sends a wave through them.
type asciiField struct {
	word *wordMask
	// drift and dense are the glyphs of the ramps.
	drift, dense [][]ui.Glyph

	last time.Time
	time float32 // seconds shown

	pointer  ui.Point // where the pointer is, in the field
	in       bool
	at       ui.Point // follows it smoothly
	presence float32  // 0 to 1, as the pointer comes and goes
	ripples  []ripple

	cols, rows int
	trail      []float32
	rowGlyphs  [alphaLevels + 1][]ui.Glyph
}

func newASCIIField() *asciiField {
	f := &asciiField{word: word()}
	font := ui.Font{Family: "monospace", Size: cellFont, Weight: 500}
	shape := func(ramp []rune) (out [][]ui.Glyph) {
		for _, r := range ramp {
			out = append(out, ui.Shape(string(r), font))
		}
		return out
	}
	f.drift, f.dense = shape(driftRamp), shape(wordRamp)
	return f
}

// moveTo and leave follow the pointer.
func (f *asciiField) moveTo(x, y float32) {
	f.pointer = ui.Point{X: x, Y: y}
	if !f.in && f.presence < 0.05 {
		f.at = f.pointer
	}
	f.in = true
}

func (f *asciiField) leave() { f.in = false }

func (f *asciiField) click(x, y float32) {
	if len(f.ripples) < 6 {
		f.ripples = append(f.ripples, ripple{x: x, y: y})
	}
}

// rippleLife is how long the wave of a click lasts, in seconds.
const rippleLife = 1.6

// step moves the field to now, over cols×rows cells, and reports whether
// it answers the pointer rather than only drifts.
func (f *asciiField) step(now time.Time, cols, rows int) bool {
	var dt float32
	if !f.last.IsZero() {
		dt = min(max(float32(now.Sub(f.last).Seconds()), 0), 0.1)
	}
	f.last = now
	f.time += dt

	if cols != f.cols || rows != f.rows {
		f.cols, f.rows = cols, rows
		f.trail = make([]float32, cols*rows)
	}
	fade := exp(-dt * 1.8)
	lit := false
	for i := range f.trail {
		if f.trail[i] > 0.004 {
			f.trail[i] *= fade
			lit = true
		} else {
			f.trail[i] = 0
		}
	}

	target := float32(0)
	if f.in {
		target = 1
	}
	f.presence += (target - f.presence) * (1 - exp(-dt*7))
	from := f.at
	k := 1 - exp(-dt*12)
	f.at.X += (f.pointer.X - f.at.X) * k
	f.at.Y += (f.pointer.Y - f.at.Y) * k
	if dt > 0 && f.in {
		speed := hypot(f.at.X-from.X, f.at.Y-from.Y) / dt
		f.leaveTrail(min(speed/500, 1) * 0.8)
	}

	for i := range f.ripples {
		f.ripples[i].age += dt
	}
	f.ripples = slices.DeleteFunc(f.ripples, func(r ripple) bool { return r.age >= rippleLife })
	return lit || f.in || f.presence > 0.01 || len(f.ripples) > 0
}

// leaveTrail lights the cells around the pointer.
func (f *asciiField) leaveTrail(strength float32) {
	const radius = 46
	if strength < 0.02 {
		return
	}
	c0, c1 := max(int((f.at.X-2*radius)/cellWidth), 0), min(int((f.at.X+2*radius)/cellWidth), f.cols-1)
	r0, r1 := max(int((f.at.Y-2*radius)/cellHeight), 0), min(int((f.at.Y+2*radius)/cellHeight), f.rows-1)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			dx, dy := (float32(c)+0.5)*cellWidth-f.at.X, (float32(r)+0.5)*cellHeight-f.at.Y
			cell := &f.trail[r*f.cols+c]
			*cell = max(*cell, strength*exp(-(dx*dx+dy*dy)/(radius*radius)))
		}
	}
}

// fieldReach is how far around the word the drift shows, in DIPs.
const fieldReach = 200

// draw paints the field over r, the word in wordBox and nothing behind the
// text in quiet, both in the window.
func (f *asciiField) draw(p *ui.Painter, r, wordBox, quiet ui.Rect, ink s.Color) {
	cols, rows := int(r.W/cellWidth), int(r.H/cellHeight)
	if cols <= 0 || rows <= 0 {
		return
	}
	still := p.ReduceMotion()
	active := f.step(p.Now(), cols, rows)
	t, intro := f.time, smooth(f.time/0.9)
	if still {
		// At rest, as the desktop asks: no drift, no pushing.
		t, intro, active = 4, 1, false
	} else if active || intro < 1 {
		p.AnimationFrameRate(60)
	} else {
		p.AnimationFrameRate(30)
	}
	presence := f.presence
	if still {
		presence = 0
	}

	ink = p.Theme().Resolve(ink)
	left := r.X + (r.W-float32(cols)*cellWidth)/2
	top := r.Y + (r.H-float32(rows)*cellHeight)/2
	scale := float32(0)
	if wordBox.W > 0 {
		scale = float32(f.word.w) / wordBox.W
	}

	for row := range rows {
		for i := range f.rowGlyphs {
			f.rowGlyphs[i] = f.rowGlyphs[i][:0]
		}
		y := top + (float32(row)+0.5)*cellHeight
		for col := range cols {
			x := left + (float32(col)+0.5)*cellWidth

			// How far the pointer and the waves push the character, and
			// how much they light it.
			var pushX, pushY, glow float32
			if presence > 0.01 {
				dx, dy := x-r.X-f.at.X, y-r.Y-f.at.Y
				if d2 := dx*dx + dy*dy; d2 < 220*220 {
					near := presence * exp(-d2/(72*72))
					d := sqrt(d2) + 0.01
					pushX, pushY = dx/d*near*22, dy/d*near*22
					glow = near * 0.45
				}
			}
			if !still {
				glow += f.trail[row*cols+col] * 0.6
				for _, w := range f.ripples {
					dx, dy := x-r.X-w.x, y-r.Y-w.y
					d := hypot(dx, dy) + 0.01
					off := (d - w.age*440) / 34
					if off > 3 || off < -3 {
						continue
					}
					wave := exp(-off*off) * (1 - w.age/rippleLife)
					pushX, pushY = pushX+dx/d*wave*14, pushY+dy/d*wave*14
					glow += wave * 0.55
				}
			}

			// The word, seen through the push.
			var cover float32
			if scale > 0 {
				cover = f.word.cover((x-pushX-wordBox.X)*scale, (y-pushY-wordBox.Y)*scale, cellWidth*scale, cellHeight*scale)
			}
			var glyph []ui.Glyph
			var alpha float32
			if cover > 0.12 {
				shimmer := 0.5 + 0.5*sin(x*0.016+y*0.028-t*1.3)
				density := cover * (0.62 + 0.38*shimmer)
				glyph = pick(f.dense, density)
				alpha = min(0.25+0.7*density+glow*0.2, 1) * smooth(intro*2-(x-wordBox.X)/max(wordBox.W, 1))
			} else {
				noise := sin(x*0.011+t*0.45+1.7*sin(y*0.013-t*0.31)) +
					sin(y*0.019-t*0.38+1.4*sin(x*0.008+t*0.22)) +
					sin((x+y)*0.009+t*0.27)
				noise = (noise/3 + 1) / 2
				// Fainter toward the edges, and behind the text.
				ex, ey := (x-r.X)/r.W*2-1, (y-r.Y)/r.H*2-1
				edge := smooth((1 - max(abs(ex), abs(ey))) * 3)
				value := noise*noise*0.75 + glow
				// It is a halo of the word: faint, and gone well before the
				// card's edges. The pointer lights it anywhere.
				near := float32(0)
				if wordBox.W > 0 {
					near = 1 - smooth(outside(x, y, wordBox)/fieldReach)
				}
				alpha = min(noise*noise*0.14*near+glow*0.42, 0.6) * edge * intro
				alpha *= smooth(outside(x, y, quiet) / 72)
				alpha *= 0.35 + 0.65*smooth(outside(x, y, wordBox)/40)
				// Each cell differs a little, so that the drift is a
				// texture rather than bands.
				glyph = pick(f.drift, value+(grain(col, row)-0.5)*0.3)
			}
			level := int(alpha*alphaLevels + 0.5)
			if level <= 0 || len(glyph) == 0 {
				continue
			}
			g := glyph[0]
			g.X += float32(col) * cellWidth
			f.rowGlyphs[min(level, alphaLevels)] = append(f.rowGlyphs[min(level, alphaLevels)], g)
		}
		for level, glyphs := range f.rowGlyphs {
			if len(glyphs) > 0 {
				p.Glyphs(glyphs, left, y+cellFont*0.35, ink.Alpha(float32(level)/alphaLevels))
			}
		}
	}
}

// pick returns the glyph of ramp for v, from 0 to 1.
func pick(ramp [][]ui.Glyph, v float32) []ui.Glyph {
	return ramp[min(max(int(v*float32(len(ramp))), 0), len(ramp)-1)]
}

// grain returns a number of a cell's own, from 0 to 1.
func grain(col, row int) float32 {
	h := uint32(col)*374761393 + uint32(row)*668265263
	h = (h ^ h>>13) * 1274126177
	return float32((h^h>>16)&0xffff) / 0xffff
}

// outside returns how far a point is outside of r, 0 inside.
func outside(x, y float32, r ui.Rect) float32 {
	return hypot(max(r.X-x, x-r.X-r.W, 0), max(r.Y-y, y-r.Y-r.H, 0))
}

// smooth eases v, clamped from 0 to 1, in and out.
func smooth(v float32) float32 {
	v = min(max(v, 0), 1)
	return v * v * (3 - 2*v)
}

func exp(v float32) float32      { return float32(math.Exp(float64(v))) }
func sin(v float32) float32      { return float32(math.Sin(float64(v))) }
func sqrt(v float32) float32     { return float32(math.Sqrt(float64(v))) }
func abs(v float32) float32      { return max(v, -v) }
func hypot(x, y float32) float32 { return sqrt(x*x + y*y) }
