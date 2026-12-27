package main

import (
	"math"
	"math/rand/v2"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// sky is what the empty state's card shows behind the commands: a sky typed on
// a terminal, in characters of one color. It has stars and constellations,
// clusters, nebulae and other galaxies, which slowly sway, and what flies
// across it: meteors, comets and satellites.
//
// It is drawn in two passes. The first makes field, a pixel for each
// character: a shader tells how bright the sky is there, and the constellations
// and what flies put their characters over it. The second types them, from the
// pictures of the characters in type.
type sky struct {
	field, typed *ui.Canvas
	typedAt      float32 // the scale typed is for

	last  time.Time
	time  float32 // seconds shown
	stops bool

	meteors    [3]meteor
	comet      flight
	satellites [2]flight
}

// meteor is a shooting star. Now and then some come one after another.
type meteor struct {
	x, y   float32 // where it begins, as a part of the card
	dx, dy float32 // its direction
	age    float32 // seconds, negative until it comes
}

// flight is the way of a comet or a satellite across the card.
type flight struct {
	from, to float32 // where it crosses the left and the right edge, as parts of the height
	back     bool    // from right to left
	lasts    float32 // seconds
	age      float32 // negative until it comes
	// train is how many satellites follow each other, as they do soon after
	// a launch. A lone one may tumble, and blink.
	train  int
	blinks bool
}

// skyType are the characters of the sky. The first skyShades of them go from
// clear to dense.
const (
	skyType   = " .:-=+*coxX%#@_/\\|'O[]"
	skyShades = 14
	// Their cells, in DIPs, and the size of the font in them.
	cellWidth, cellHeight = 5, 10
	skyFont               = 8.5
)

const (
	// meteorLasts is how long a meteor is seen, in seconds.
	meteorLasts = 1.1
	// skyStart is the time it starts at, and all it shows with Reduce Motion.
	skyStart = 40
	// constellationLasts is how long the lines of a constellation take to
	// draw themselves, stay and fade, before those of the next.
	constellationLasts = 11
)

// constellation is a figure of stars around a place in the sky, both in parts
// of the card. Its stars are x, y and brightness, in units of its size.
type constellation struct {
	x, y, size float32
	stars      [][3]float32
	lines      [][2]int
}

var constellations = []constellation{
	{ // The Big Dipper
		x: 0.2, y: 0.33, size: 0.17,
		stars: [][3]float32{{-1.2, -0.38, 0.9}, {-0.72, -0.42, 0.95}, {-0.36, -0.22, 0.95}, {0.02, -0.06, 0.6}, {0.2, 0.36, 0.8}, {0.82, 0.34, 0.85}, {0.9, -0.16, 1}},
		lines: [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 3}},
	},
	{ // Orion
		x: 0.68, y: 0.76, size: 0.16,
		stars: [][3]float32{{-0.5, -0.8, 1}, {0.42, -0.72, 0.8}, {-0.14, 0.04, 0.85}, {0.02, -0.02, 0.85}, {0.18, -0.09, 0.8}, {-0.36, 0.86, 0.75}, {0.54, 0.78, 1}, {0.02, -1.08, 0.5}},
		lines: [][2]int{{7, 0}, {7, 1}, {0, 2}, {1, 4}, {2, 3}, {3, 4}, {2, 5}, {4, 6}, {5, 6}},
	},
	{ // Cassiopeia
		x: 0.56, y: 0.12, size: 0.1,
		stars: [][3]float32{{-1, -0.24, 0.8}, {-0.52, 0.34, 0.95}, {0, -0.1, 1}, {0.46, 0.42, 0.85}, {0.98, -0.3, 0.95}},
		lines: [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}},
	},
	{ // Cygnus
		x: 0.93, y: 0.5, size: 0.12,
		stars: [][3]float32{{0.86, -0.52, 1}, {0.36, -0.2, 0.85}, {-0.24, 0.16, 0.55}, {-0.92, 0.6, 0.8}, {0.02, -0.86, 0.75}, {0.72, 0.5, 0.8}},
		lines: [][2]int{{0, 1}, {1, 2}, {2, 3}, {4, 1}, {1, 5}},
	},
	{ // Leo
		x: 0.36, y: 0.88, size: 0.12,
		stars: [][3]float32{{0.72, 0.42, 1}, {0.68, 0.02, 0.7}, {0.42, -0.2, 0.9}, {0.52, -0.56, 0.6}, {0.86, -0.7, 0.65}, {-0.62, -0.06, 0.8}, {-1.06, 0.36, 0.95}, {-0.56, 0.38, 0.75}},
		lines: [][2]int{{4, 3}, {3, 2}, {2, 1}, {1, 0}, {2, 5}, {5, 6}, {6, 7}, {7, 0}},
	},
}

// skyShader tells what is in each cell: how bright what glows is there, in
// red, and a star, in green.
var skyShader = shader.MustCompile(`package main

var Quiet vec4 // the middle of the commands, and half their size
var Size vec2 // of the card
var Cell vec2 // the size of a character
var Time float
var Turn float // how far the sky is turned
var Comet vec4 // where its head is, and its direction
var Tail float // how bright the comet is

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1030))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x * 7.31)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), f.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), f.x), f.y)
}

// clouds is noise of four sizes.
func clouds(p vec2) float {
	return noise(p)*0.5 + noise(p*2.1+7)*0.27 + noise(p*4.3+19)*0.15 + noise(p*8.9+41)*0.08
}

func turn(p vec2, a float) vec2 {
	c := cos(a)
	s := sin(a)
	return vec2(p.x*c+p.y*s, p.y*c-p.x*s)
}

// milky is how much of the Milky Way there is at p, from the middle.
func milky(p vec2) float {
	y := turn(p, 0.6).y / (min(Size.x, Size.y) * 0.24)
	return exp(-y * y)
}

// star is how bright the star in the cell around p is, of a layer turned by a
// with one in some of its squares wide across, and more in the Milky Way. Those
// of a cluster of the size held, if not 0, are around the middle instead.
func star(p vec2, a, wide, some, seed, held float) float {
	q := turn(p, a)
	cell := floor(q / wide)
	h := hash(cell + seed)
	if h > some*1.45 {
		return 0
	}
	middle := (cell + 0.5) * wide
	if held > 0 {
		some *= exp(-dot(middle, middle) / (held * held))
	} else {
		some *= 0.5 + 0.95*milky(middle)
	}
	if h > some {
		return 0
	}
	at := (cell + 0.28 + 0.44*vec2(hash(cell+seed+3.7), hash(cell+seed+9.1))) * wide
	off := abs(turn(at-q, -a))
	if off.x > Cell.x*0.5 || off.y > Cell.y*0.5 {
		return 0
	}
	k := h / some
	twinkle := 0.72 + 0.28*sin(Time*(0.6+1.9*fract(k*7.3))+k*60)
	return (0.2 + 0.8*(1-k)*(1-k)) * twinkle
}

// nebula is a cloud of gas around the middle of p, lit from within, with
// threads and dark dust.
func nebula(p vec2, r, seed float) float {
	d := length(p) / r
	if d > 1.25 {
		return 0
	}
	q := p/r*2.3 + seed
	drift := vec2(Time*0.011, -Time*0.007)
	bend := vec2(clouds(q+drift), clouds(q+5.2-drift))
	gas := clouds(q + bend*2.1)
	thread := 1 - abs(2*clouds(q*1.5+bend*2.6+drift*2)-1)
	dust := smoothstep(0.42, 0.72, clouds(q*1.7+bend*1.4+31))
	edge := smoothstep(1.2, 0.1, d+0.55*(gas-0.5))
	v := edge * (smoothstep(0.4, 0.72, gas)*0.62 + pow(thread, 7)*0.4*smoothstep(0.38, 0.62, gas))
	return v * (1 - 0.86*dust)
}

// spiral is a galaxy of two arms, seen at an angle.
func spiral(p vec2, r float) float {
	q := turn(p, 0.5)
	q.y /= 0.62
	d := length(q) / r
	if d > 1.5 {
		return 0
	}
	a := atan2(q.y, q.x) - Time*0.035
	wind := a + 2.7*log(d+0.05)
	arm := 0.5 + 0.5*cos(2*wind)
	arm *= arm
	at := vec2(cos(a), sin(a)) * d * 6
	grain := 0.55 + 0.75*noise(at*1.7)
	edge := smoothstep(1.45, 0.75, d)
	return arm*grain*exp(-d*1.5)*edge*1.15 + 0.1*exp(-d*2)*edge + 1.6*exp(-d*d*34)
}

// edgeOn is a galaxy seen from its side, with the dust across it.
func edgeOn(p vec2, r float) float {
	q := turn(p, -0.42)
	x := abs(q.x) / r
	if x > 1.6 || abs(q.y) > r*0.5 {
		return 0
	}
	y := q.y / (r * 0.055)
	disk := exp(-x*2.8) * exp(-abs(y)) * smoothstep(1.6, 0.8, x)
	bulge := exp(-dot(q, q*vec2(1, 2.6))/(r*r*0.018))
	dust := 0.75 * exp(-y*y*7) * smoothstep(1.2, 0, x)
	return (disk*0.65 + bulge*0.55) * (1 - dust)
}

// smudge is a galaxy too far to tell its shape.
func smudge(p vec2, r, a, flat float) float {
	q := turn(p, a)
	q.y /= flat
	return 0.5 * exp(-length(q)*2.6/r)
}

func Fragment(dst vec4, pos vec2) vec4 {
	at := (floor(pos) + 0.5) * Cell
	off := max(abs(at-Quiet.xy)-Quiet.zw, vec2(0))
	quiet := smoothstep(0, 1, length(off)/90)
	if quiet == 0 {
		return vec4(0, 0, 0, 1)
	}

	p := at - Size*0.5
	far := turn(p, Turn)
	unit := min(Size.x, Size.y)

	// The stars, the near ones swaying more.
	stars := star(p, Turn, 22, 0.2, 1, 0)
	stars = max(stars, star(p, Turn*1.12, 47, 0.3, 31, 0))
	stars = max(stars, star(p, Turn*1.3, 118, 0.36, 67, 0))

	v := milky(far) * smoothstep(0.48, 0.8, clouds(far*0.011+3)) * 0.2
	v += 1.15 * nebula(far-Size*vec2(-0.3, 0.22), unit*0.42, 2)
	v += 0.7 * nebula(far-Size*vec2(0.1, 0.42), unit*0.3, 23)
	v += spiral(far-Size*vec2(0.29, -0.2), unit*0.27)
	v += 1.1 * edgeOn(far-Size*vec2(-0.2, -0.37), unit*0.17)
	v += smudge(far-Size*vec2(0.08, -0.3), unit*0.03, 0.7, 0.5)
	v += smudge(far-Size*vec2(-0.45, -0.1), unit*0.028, -0.4, 0.6)
	v += smudge(far-Size*vec2(0.13, 0.41), unit*0.03, 1.9, 0.45)

	// A globular cluster, thousands of stars held together, and an open one
	// in the haze it was born in.
	c := far - Size*vec2(0.38, 0.26)
	r := unit * 0.055
	d := length(c) / r
	if d < 3 {
		k := hash(floor(pos) + 77)
		glow := exp(-d * d * 0.8)
		if k < glow*1.3 {
			v += (0.25 + 0.75*glow) * (0.55 + 0.45*fract(k*19)) * (0.86 + 0.14*sin(Time*(0.8+2*fract(k*31))+k*90))
		}
	}
	c = p - turn(Size*vec2(-0.4, -0.31), -Turn)
	r = unit * 0.1
	d = length(c) / r
	if d < 2.6 {
		stars = max(stars, star(c, Turn, 17, 0.85, 131, r))
		v += exp(-d*d*1.1) * (0.06 + 0.2*smoothstep(0.3, 0.9, clouds(c*0.03+vec2(Time*0.01, 0))))
	}

	if Tail > 0 {
		// A straight tail of gas, and a wider one of dust, which bends.
		m := at - Comet.xy
		along := -dot(m, Comet.zw)
		aside := dot(m, vec2(-Comet.w, Comet.z))
		v += Tail * 0.9 * exp(-dot(m, m)/140)
		if along > 0 && along < 260 {
			left := 1 - along/260
			gas := 0.75 * left * left * exp(-aside*aside/(22+along*0.1))
			bent := aside - along*along*0.0011
			w := 7 + along*0.11
			ray := 0.6 + 0.8*noise(vec2(bent/w*3, along*0.03-Time*1.5))
			v += Tail * (gas + 0.5*left*left*ray*exp(-bent*bent/(w*w)))
		}
	}

	v = 1 - exp(-1.7*max(v-0.035, 0)) // the sky is black, and nothing burns out
	return vec4(v*quiet, stars*quiet, 0, 1)
}
`)

// typeShader types what is in field.
var typeShader = shader.MustCompile(`package main

// Dark is 1 on a dark card, whose sky is of light, and 0 on a light one, whose
// sky is of ink.
var Dark float
var Cell vec2 // in pixels
var Shades float

func Fragment(dst vec4, pos vec2) vec4 {
	at := floor(pos * pixelScale())
	cell := floor(at / Cell)
	is := image0At(cell + 0.5)
	put := floor(is.b*255/8 + 0.5)
	kind := put
	alpha := is.g
	if put == 0 {
		// A star, or else what glows, in as many shades as there are
		// characters. Its cells differ a little, for no steps to show.
		grain := fract(sin(dot(cell, vec2(12.9898, 78.233))) * 43758.5453)
		kind = floor(clamp(is.r*1.08*Shades+(grain-0.5)*0.5, 0, Shades-1))
		alpha = 0.2 + 0.75*is.r
		if is.g > 0.06 && is.g > is.r*0.7 {
			kind = 1
			if is.g > 0.34 {
				kind = 5
			}
			if is.g > 0.62 {
				kind = 6
			}
			alpha = 0.3 + 0.7*is.g
		}
	}
	if kind == 0 {
		return vec4(0)
	}
	ink := image1At(vec2(kind*Cell.x, 0) + at - cell*Cell + 0.5).a
	alpha *= ink * mix(0.78, 1, Dark)
	return vec4(vec3(Dark*alpha), alpha)
}
`)

func newSky() *sky {
	n := &sky{time: skyStart}
	for i := range n.meteors {
		n.meteors[i].age = -3 - 6*float32(i)
	}
	n.comet = newFlight(24, -9)
	n.satellites[0] = newFlight(26, -1)
	n.satellites[1] = newFlight(34, -18)
	return n
}

// newFlight is a way across the card that takes about lasts seconds and
// begins at age.
func newFlight(lasts, age float32) flight {
	f := flight{
		from: 0.05 + 0.9*rand.Float32(), to: 0.05 + 0.9*rand.Float32(), back: rand.IntN(2) == 0,
		lasts: lasts * (0.85 + 0.3*rand.Float32()), age: age, train: 1, blinks: rand.IntN(3) == 0,
	}
	if rand.IntN(5) == 0 {
		f.train, f.blinks = 8, false
	}
	return f
}

// at is where f is in r at age, and its direction. It begins and ends reach
// past the edges.
func (f flight) at(r ui.Rect, age, reach float32) (x, y, dx, dy float32) {
	w, h := r.W+2*reach, r.H*(f.to-f.from)
	k := age / f.lasts
	x, y, dx = -reach+w*k, r.H*f.from+h*k, w
	if f.back {
		x, dx = r.W-x, -w
	}
	long := float32(math.Hypot(float64(dx), float64(h)))
	return x, y, dx / long, h / long
}

// swayed is how far the sky is turned at time: to and fro, too slowly to see
// it stop.
func swayed(time float32) float32 { return 0.14 * sin(time*0.028) }

// draw paints it in r. It is quiet around the middle, over a box of the size
// given. It rests while the window is not active.
func (n *sky) draw(p *ui.Painter, r ui.Rect, quiet ui.Point, dark, active bool) {
	now, still := p.Now(), p.ReduceMotion()
	var dt float32
	if !n.last.IsZero() && !n.stops {
		dt = min(max(float32(now.Sub(n.last).Seconds()), 0), 0.1)
	}
	n.last = now
	if !still {
		n.pass(dt)
	}

	scale := p.Scale()
	cw, ch := rounded(cellWidth*scale), rounded(cellHeight*scale) // in pixels
	columns, rows := int(math.Ceil(float64(r.W*scale/cw))), int(math.Ceil(float64(r.H*scale/ch)))
	if n.field == nil || !sized(n.field, columns, rows) {
		n.field = ui.NewCanvas(columns, rows)
	}
	if n.typed == nil || n.typedAt != scale {
		n.typedAt = scale
		n.typed = ui.NewCanvas(int(cw)*len(skyType), int(ch))
		n.typed.Draw(p, func(cp *ui.Painter) {
			for i, c := range skyType {
				l := cp.ShapeText(string(c), s.Of(s.Font("monospace"), s.FontSize(skyFont*scale), s.FontWeight(s.Medium)), 0)
				w, h := l.Width, l.Height
				cp.Text(l, float32(i)*cw+(cw-w)/2, (ch-h)/2, s.RGB(255, 255, 255))
			}
		})
	}

	falling := false
	n.field.Draw(p, func(cp *ui.Painter) {
		const reach = 280 // the comet's tail leaves after it
		cx, cy, cdx, cdy := n.comet.at(r, n.comet.age, reach)
		tail := float32(0)
		if n.comet.age > 0 && !still {
			tail = 1
		}
		turned := swayed(n.time)
		skyShader.Draw(cp, ui.Rect{W: float32(columns), H: float32(rows)}, shader.Options{Uniforms: map[string]any{
			"Quiet": []float32{r.W / 2, r.H / 2, quiet.X / 2, quiet.Y / 2}, "Cell": []float32{cw / scale, ch / scale},
			"Size": []float32{r.W, r.H}, "Time": n.time, "Turn": turned, "Comet": []float32{cx, cy, cdx, cdy}, "Tail": tail,
		}})
		t := typist{cp: cp, w: cw / scale, h: ch / scale, r: r, quiet: quiet}
		n.typeConstellations(t, turned, still)
		if still {
			return
		}
		for _, m := range n.meteors {
			if m.age <= 0 {
				continue
			}
			falling = true
			far, bright := 420*m.age, sin(pi*min(m.age/meteorLasts, 1))
			x, y := m.x*r.W+m.dx*far, m.y*r.H+m.dy*far
			t.line(x-150*m.dx, y-150*m.dy, x, y, func(k float32) float32 { return bright * k * k })
			t.put(x, y, '*', bright)
		}
		if tail > 0 {
			t.put(cx, cy, '@', 1)
		}
		n.typeSatellites(t)
	})
	shade := float32(0)
	if dark {
		shade = 1
	}
	typeShader.Draw(p, r, shader.Options{
		Images:   [4]*ui.Bitmap{n.field.Bitmap(), n.typed.Bitmap()},
		Uniforms: map[string]any{"Dark": shade, "Cell": []float32{cw, ch}, "Shades": float32(skyShades)},
	})

	switch n.stops = still || !active && !falling; {
	case n.stops:
	case falling:
		p.AnimationFrameRate(30)
	default:
		p.AnimationFrameRate(15) // characters do not glide
	}
}

func sized(c *ui.Canvas, w, h int) bool {
	cw, ch := c.Size()
	return cw == w && ch == h
}

// typist puts characters in the cells of the sky, w wide and h high, which
// covers r, over what the shader has there.
type typist struct {
	cp    *ui.Painter
	w, h  float32
	r     ui.Rect
	quiet ui.Point
}

// put puts c in the cell at (x, y).
func (t typist) put(x, y float32, c byte, alpha float32) {
	ox, oy := max(abs(x-t.r.W/2)-t.quiet.X/2, 0), max(abs(y-t.r.H/2)-t.quiet.Y/2, 0)
	alpha *= min(float32(math.Hypot(float64(ox), float64(oy)))/90, 1)
	if x < 0 || y < 0 || x >= t.r.W || y >= t.r.H || alpha < 0.05 {
		return
	}
	t.cp.Fill(ui.Rect{X: floor(x / t.w), Y: floor(y / t.h), W: 1, H: 1},
		s.RGB(0, uint8(255*min(alpha, 1)), uint8(8*strings.IndexByte(skyType, c))), 0)
}

// line types a line from (x0, y0) to (x1, y1), as bright as bright says for
// each part of its way.
func (t typist) line(x0, y0, x1, y1 float32, bright func(k float32) float32) {
	dx, dy := (x1-x0)/t.w, (y1-y0)/t.h
	steps := int(max(abs(dx), abs(dy)))
	for i := range steps {
		k := (float32(i) + 0.5) / float32(steps)
		x, y := x0+(x1-x0)*k, y0+(y1-y0)*k
		c := byte('|')
		switch {
		case abs(dy) < 0.32*abs(dx):
			// A flat one goes up and down within its cells.
			switch at := y/t.h - floor(y/t.h); {
			case at < 0.3:
				c = '\''
			case at < 0.7:
				c = '-'
			default:
				c = '_'
			}
		case abs(dx) < 0.35*abs(dy):
		case (dx > 0) == (dy > 0):
			c = '\\'
		default:
			c = '/'
		}
		t.put(x, y, c, bright(k))
	}
}

// pass has dt seconds go by.
func (n *sky) pass(dt float32) {
	n.time += dt
	for i := range n.meteors {
		m := &n.meteors[i]
		if m.age += dt; m.age < meteorLasts && m.dy != 0 {
			continue
		}
		turn, wait := pi*(0.12+0.2*rand.Float32()), 9+12*rand.Float32()
		if m.dy == 0 { // the first
			wait = -m.age
		}
		*m = meteor{x: 0.05 + 0.75*rand.Float32(), y: 0.45 * rand.Float32(), dx: sin(turn + pi/2), dy: sin(turn), age: -wait}
	}
	if n.comet.age += dt; n.comet.age > n.comet.lasts {
		n.comet = newFlight(24, -20-20*rand.Float32())
	}
	for i := range n.satellites {
		if f := &n.satellites[i]; f.age > f.lasts+float32(f.train) {
			*f = newFlight(30, -4-14*rand.Float32())
		} else {
			f.age += dt
		}
	}
}

// typeConstellations types the stars of the constellations, and the lines of
// one after another.
func (n *sky) typeConstellations(t typist, turned float32, still bool) {
	r := t.r
	unit := min(r.W, r.H)
	c, sn := cos(turned), sin(turned)
	place := func(f constellation, i int) (x, y float32) {
		x = (f.x-0.5)*r.W + f.stars[i][0]*f.size*unit
		y = (f.y-0.5)*r.H + f.stars[i][1]*f.size*unit
		return x*c - y*sn + r.W/2, y*c + x*sn + r.H/2
	}
	turn := n.time / constellationLasts
	drawn := int(turn) % len(constellations)
	age := (turn - float32(int(turn))) * constellationLasts
	for i, f := range constellations {
		if i == drawn || still {
			// The lines go from star to star, and fade together.
			grown := min(max((age-0.5)/3.5, 0), 1) * float32(len(f.lines))
			alpha := 0.6 * min(max((constellationLasts-age)/2, 0), 1)
			if still {
				grown, alpha = float32(len(f.lines)), 0.4
			}
			for j, l := range f.lines {
				part := min(max(grown-float32(j), 0), 1)
				x0, y0 := place(f, l[0])
				x1, y1 := place(f, l[1])
				t.line(x0, y0, x0+(x1-x0)*part, y0+(y1-y0)*part, func(float32) float32 { return alpha })
			}
		}
		for j, star := range f.stars {
			x, y := place(f, j)
			bright := star[2] * (0.84 + 0.16*sin(n.time*(0.8+0.23*float32(j))+float32(i*7+j)*1.7))
			kind := byte('*')
			switch {
			case star[2] < 0.65:
				kind = '+'
			case star[2] > 0.92:
				kind = 'O'
			}
			t.put(x, y, kind, bright)
			// The brightest flare now and then.
			if flare := bright - 0.9; flare > 0 && star[2] > 0.92 {
				t.put(x-t.w, y, '-', 0.3+5*flare)
				t.put(x+t.w, y, '-', 0.3+5*flare)
			}
		}
	}
}

// typeSatellites types the satellites: those that follow each other as points,
// which flare as the sun catches them, and a lone one with its panels.
func (n *sky) typeSatellites(t typist) {
	for _, f := range n.satellites {
		for i := range f.train {
			age := f.age - 0.55*float32(i)
			if age < 0 || age > f.lasts {
				continue
			}
			x, y, _, _ := f.at(t.r, age, 20)
			off := (age/f.lasts - 0.55) * 14
			flare := exp(-off * off)
			alpha := 0.6 + 0.4*flare
			if f.train > 1 {
				kind := byte('.')
				if flare > 0.4 {
					kind = '*'
				}
				t.put(x, y, kind, alpha)
				continue
			}
			for j, c := range []byte("[=O=]") {
				lit := alpha
				if f.blinks && c == 'O' {
					beat := sin(age * 2.6)
					lit *= 0.3 + 0.7*beat*beat
				}
				t.put(x+float32(j-2)*t.w, y, c, lit)
			}
		}
	}
}

const pi = math.Pi

func exp(v float32) float32     { return float32(math.Exp(float64(v))) }
func sin(v float32) float32     { return float32(math.Sin(float64(v))) }
func cos(v float32) float32     { return float32(math.Cos(float64(v))) }
func abs(v float32) float32     { return max(v, -v) }
func floor(v float32) float32   { return float32(math.Floor(float64(v))) }
func rounded(v float32) float32 { return float32(math.Round(float64(v))) }
