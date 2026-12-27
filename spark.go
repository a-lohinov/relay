package main

import (
	"math/rand/v2"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// spark is how the rows show a shell and the agents that Relay knows best: a
// little flame with a face, in the colors of the program, whose pose tells
// how it is. Other programs have their logos.
type spark struct {
	colors [inks]s.Color
	// ears are how many of its sides burn; the second has a spark of its own.
	ears int
}

// ink is a color of a spark's pixels, none for the clear ones.
type ink uint8

const (
	none  ink = iota
	body      // the flame
	base      // what it stands on
	inner     // the lighter flame in it
	core      // the lightest, in the middle
	line      // the eyes and the mouth
	glint     // in the eyes
	cheek
	smoke
	ash
	alarm // the exclamation mark
	love  // the heart
	inks
)

// mood is what a spark's pose tells.
type mood uint8

const (
	// moodAwake sways and blinks now and then, and falls asleep after
	// sleepAfter.
	moodAwake mood = iota
	// moodWorking burns high and looks around.
	moodWorking
	// moodAsleep is a small flame, breathing.
	moodAsleep
	// moodAlert waves, its eyes wide open, for the user to come.
	moodAlert
	// moodDone is glad that something is ready, until it is seen.
	moodDone
	// moodFailed has almost gone out.
	moodFailed
)

// The size of a program's icon in the rows: that of the sparks, a DIP for
// each of their pixels, in the middle of which are the logos.
const (
	programWidth  = 22
	programHeight = 18
	logoSize      = 16
	// sparkRise is how far up a spark is drawn: it burns from the bottom of
	// its picture, with room over it for the tall ones, and the calm one is to
	// be level with the text beside it.
	sparkRise = 3
)

func sparkOf(ears int, flame, foot, light, middle, face, blush string) *spark {
	c := &spark{ears: ears}
	c.colors = [inks]s.Color{
		body: s.Hex(flame), base: s.Hex(foot), inner: s.Hex(light), core: s.Hex(middle), line: s.Hex(face), glint: s.Hex("#ffffff"), cheek: s.Hex(blush),
		smoke: s.Hex("#9a9aa3"), ash: s.LightDark(s.Hex("#55555e"), s.Hex("#6d6d77")), alarm: s.Hex("#f0a33a"), love: s.Hex("#f0829c"),
	}
	return c
}

var (
	shellSpark = sparkOf(1, "#3fc587", "#2a9d68", "#a8f3cb", "#d6fbe6", "#0d2f20", "#2f9a68")
	// sparks are the agents', by their logos.
	sparks = map[string]*spark{
		"claude": sparkOf(2, "#f27b35", "#d4551c", "#ffc05a", "#ffe6a3", "#3a1508", "#ef6a3a"),
		"codex":  sparkOf(0, "#5a74f5", "#3f55cf", "#9dc0ff", "#dcebff", "#121a4d", "#7d8bf5"),
	}
)

// sparkFor is the spark of a program's icon, nil for one that has its logo.
func sparkFor(icon *ui.SVG) *spark {
	if icon == terminalIcon {
		return shellSpark
	}
	for logo, c := range sparks {
		if own, ok := icons.Load(logo); ok && own.(*ui.SVG) == icon {
			return c
		}
	}
	return nil
}

// moodOf is the mood of the program in p, unread whether the user has not
// seen yet what it did.
func (p *pane) moodOf(unread bool) mood {
	switch p.report.Get().state {
	case agentBlocked:
		return moodAlert
	case agentFailed:
		return moodFailed
	case agentWorking:
		return moodWorking
	}
	switch {
	case p.tool.Get() == "" && p.elapsed.Get() > 0:
		return moodWorking
	case unread && p.tool.Get() == "" && p.result.Get().outcome == outcomeFailed:
		return moodFailed
	case unread:
		return moodDone
	}
	return moodAwake
}

// awake is the mood of the sparks that stand for programs not running.
func awake() mood { return moodAwake }

// drawProgram makes the icon of a program, and follows it and its mood.
func drawProgram(icon func() *ui.SVG, feels func() mood) {
	ui.DynamicOn(icon, func(svg *ui.SVG) {
		ui.Row().Style(s.Width(programWidth), s.Height(programHeight), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), appear).Children(func() {
			c := sparkFor(svg)
			if c == nil {
				drawLogo(svg, logoSize)
				return
			}
			// Drawings do not follow signals: the mood repaints this one.
			pose := &pose{offset: rand.IntN(blinkEvery)}
			box := ui.Box().Style(s.Width(programWidth), s.Height(programHeight), s.Y(-sparkRise)).Draw(func(p *ui.Painter, r ui.Rect) { c.draw(p, r, pose) })
			box.OnHover(func(in bool) {
				pose.petted = in
				box.Repaint()
			})
			ui.Effect(func() {
				if m := feels(); m != pose.mood {
					pose.mood, pose.since = m, time.Time{}
				}
				box.Repaint()
			})
		})
	})
}

// pose is what a spark does.
type pose struct {
	mood mood
	// since is when the mood began, zero until it is drawn.
	since time.Time
	// petted is set with the pointer over it, which it likes.
	petted bool
	// offset is a number of frames, for those of different rows not to blink
	// together.
	offset int
}

const (
	// frame is how long each of the pictures of a spark shows.
	frame = 125 * time.Millisecond
	// blinkEvery is how often, in frames, an awake one sways and blinks. It
	// is still in between, for idle rows to cost nothing.
	blinkEvery = 48
	swayFor    = 12
	// sleepAfter is how long nothing happens until it falls asleep.
	sleepAfter = 2 * time.Minute
	// cheerFor is how long one that is done jumps, and one that failed
	// smokes.
	cheerFor = 6 * time.Second
)

// at returns the mood to draw, its frame, and how long it stands so, 0 for
// good.
func (o *pose) at(now time.Time, still bool) (m mood, f int, stands time.Duration) {
	if o.since.IsZero() {
		o.since = now
	}
	m = o.mood
	in := now.Sub(o.since)
	switch {
	case o.petted && (m == moodAwake || m == moodDone):
		m, in = moodDone, 0
	case m == moodAwake && in >= sleepAfter:
		m = moodAsleep
	}
	if o.petted && o.mood == moodAwake {
		o.since = now // it woke up
	}
	if still {
		return m, [...]int{moodAwake: 4, moodWorking: 2, moodAsleep: 24, moodAlert: 0, moodDone: 10, moodFailed: 4}[m], 0
	}
	n := int(now.UnixMilli() / frame.Milliseconds())
	step := 1
	switch m {
	case moodAwake:
		if f = (n + o.offset) % blinkEvery; f >= swayFor {
			// Until it sways, or falls asleep.
			return m, swayFor, min(time.Duration(blinkEvery-f)*frame, sleepAfter-in)
		}
		return m, f, untilFrame(now, 1)
	case moodAsleep:
		step = 8
	case moodAlert:
		step = 4
	case moodDone:
		if in >= cheerFor {
			return m, 10, 0
		}
	case moodFailed:
		if in >= cheerFor {
			return m, 4, 0
		}
		step = 2
	}
	return m, n / step * step, untilFrame(now, step)
}

// untilFrame is how long it is until the frame after now, of those that step
// frames make.
func untilFrame(now time.Time, step int) time.Duration {
	d := time.Duration(step) * frame
	return d - time.Duration(now.UnixNano())%d
}

func (c *spark) draw(p *ui.Painter, r ui.Rect, o *pose) {
	m, f, stands := o.at(p.Now(), p.ReduceMotion())
	if stands > 0 {
		p.RepaintAfter(stands)
	}
	g := c.picture(m, f)
	for y, row := range g {
		// A rectangle for each run of a color.
		for x := 0; x < len(row); {
			from := x
			for x++; x < len(row) && row[x] == row[from]; x++ {
			}
			if row[from] != none {
				p.Fill(ui.Rect{X: r.X + float32(from), Y: r.Y + float32(y), W: float32(x - from), H: 1}, c.colors[row[from]], 0)
			}
		}
	}
}

// picture is the pixels of a spark, by rows.
type picture [programHeight][programWidth]ink

func (g *picture) rect(x, y, w, h int, c ink) {
	for j := max(y, 0); j < min(y+h, programHeight); j++ {
		for i := max(x, 0); i < min(x+w, programWidth); i++ {
			g[j][i] = c
		}
	}
}

func (g *picture) put(c ink, at ...[2]int) {
	for _, p := range at {
		g.rect(p[0], p[1], 1, 1, c)
	}
}

// The widths of a flame, from its tip down.
var (
	flameCalm = []int{2, 2, 4, 6, 8, 10, 12, 14, 14, 14, 14, 12, 8}
	flameWide = []int{4, 4, 6, 6, 8, 10, 12, 14, 14, 14, 14, 12, 8}
	flameTall = []int{2, 2, 2, 4, 4, 6, 8, 10, 12, 14, 14, 14, 14, 14, 14, 12, 8}
	flameOut  = []int{4, 8, 12, 14, 14, 14, 12, 8}
	// Asleep, it breathes between two.
	flameLow = [2][]int{{2, 6, 10, 12, 14, 14, 14, 10}, {4, 10, 14, 16, 16, 16, 12}}
)

// flame draws one whose last row is bottom, its tip leaning lean pixels, and
// returns the row of its tip.
func (g *picture) flame(bottom int, widths []int, lean float32) int {
	n := len(widths)
	top := bottom - n + 1
	for j, w := range widths {
		at := float32(j) / float32(n)
		o := round(lean * 1.6 * max(0, 1-at/0.55))
		g.rect(11-w/2+o, top+j, w, 1, body)
		if at > 0.4 && w > 8 {
			g.rect(13-w/2+o, top+j, w-4, 1, inner)
		}
		if at > 0.62 && w > 8 {
			g.rect(15-w/2, top+j, w-8, 1, core)
		}
	}
	g.rect(11-widths[n-1]/2, bottom, widths[n-1], 1, base)
	return top
}

// eyes are how a face's are.
type eyes uint8

const (
	eyesOpen eyes = iota
	eyesLeft
	eyesRight
	eyesWide
	eyesShut
	eyesHappy
	eyesHurt
)

func (g *picture) eye(x, y int, e eyes, right bool) {
	switch e {
	case eyesOpen, eyesLeft, eyesRight:
		g.rect(x, y, 2, 3, line)
		switch e {
		case eyesOpen:
			g.put(glint, [2]int{x, y})
		case eyesLeft:
			g.put(glint, [2]int{x, y + 1})
		default:
			g.put(glint, [2]int{x + 1, y + 1})
		}
	case eyesWide:
		g.rect(x-1, y, 4, 3, line)
		g.rect(x, y-1, 2, 5, line)
		g.rect(x-1, y, 2, 2, glint)
	case eyesShut:
		g.put(line, [2]int{x - 1, y + 1}, [2]int{x, y + 2}, [2]int{x + 1, y + 2}, [2]int{x + 2, y + 1})
	case eyesHappy:
		g.put(line, [2]int{x - 1, y + 2}, [2]int{x, y + 1}, [2]int{x + 1, y + 1}, [2]int{x + 2, y + 2})
	case eyesHurt:
		if right {
			g.put(line, [2]int{x + 1, y}, [2]int{x, y + 1}, [2]int{x + 1, y + 2})
		} else {
			g.put(line, [2]int{x, y}, [2]int{x + 1, y + 1}, [2]int{x, y + 2})
		}
	}
}

// face draws one whose eyes are gap pixels from the middle.
func (g *picture) face(y int, e eyes, gap int) {
	g.eye(9-gap, y, e, false)
	g.eye(11+gap, y, e, true)
	g.rect(7-gap, y+3, 2, 1, cheek)
	g.rect(13+gap, y+3, 2, 1, cheek)
	switch e {
	case eyesWide:
		g.rect(10, y+4, 2, 2, line)
	case eyesHappy:
		g.rect(10, y+4, 2, 1, line)
		g.rect(10, y+5, 2, 1, cheek)
	default:
		g.rect(10, y+4, 2, 1, line)
	}
}

// tongues burn at its sides, from row y.
func (g *picture) tongues(c *spark, f, y int) {
	o := f >> 1 & 1
	if c.ears > 0 {
		g.rect(5+o, y, 1, 2, body)
	}
	g.rect(16-o, y+1, 1, 2, body)
	if c.ears > 1 {
		g.put(inner, [2]int{4, y - 2})
	}
}

// picture draws frame f of a mood.
func (c *spark) picture(m mood, f int) *picture {
	g := &picture{}
	sway := [...]float32{0, 1, 1, 0, -1, -1}[(f>>1)%6]
	hop := 0
	if f%24 < 8 {
		hop = [...]int{0, 1, 2, 3, 3, 2, 1, 0}[f%24]
	}
	switch m {
	case moodAwake:
		top := g.flame(17, flameCalm, sway)
		g.tongues(c, f, top+3)
		e := eyesOpen
		if f >= 5 && f < 7 {
			e = eyesShut
		}
		g.face(11, e, 3)
	case moodWorking:
		w := flameWide
		if f&2 != 0 {
			w = flameTall
		}
		g.flame(17, w, sway)
		g.tongues(c, f, 4)
		e := eyesRight
		if f>>4&1 != 0 {
			e = eyesLeft
		}
		g.face(11, e, 3)
		for i, x := range [...]int{3, 18, 6, 20} {
			g.put([2]ink{body, inner}[i&1], [2]int{x, 14 - (f+i*5)%14})
		}
	case moodAlert:
		g.flame(17, flameTall, float32((f>>2&1)*6-3))
		g.face(11, eyesWide, 3)
		g.rect(20, 8, 2, 4, alarm)
		g.rect(20, 13, 2, 2, alarm)
	case moodDone:
		g.flame(17-hop, flameCalm, sway)
		g.face(11-hop, eyesHappy, 3)
		if f%24 < 16 {
			y := 1
			if f%24 < 7 {
				y = 2
			}
			g.put(love, [2]int{18, y}, [2]int{20, y}, [2]int{19, y + 3})
			g.rect(17, y+1, 5, 1, love)
			g.rect(18, y+2, 3, 1, love)
		}
	case moodAsleep:
		g.flame(17, flameLow[f>>4&1], 0)
		g.eye(7, 12, eyesShut, false)
		g.eye(13, 12, eyesShut, true)
		if z := f >> 3 & 3; z > 0 {
			y := 6 - z
			g.rect(17, y, 4, 1, smoke)
			g.put(smoke, [2]int{19, y + 1}, [2]int{18, y + 2})
			g.rect(17, y+3, 4, 1, smoke)
		}
	case moodFailed:
		g.flame(17, flameOut, 0)
		g.face(12, eyesHurt, 3)
		for i, x := range [...]int{0, 3, -2, 4, 1} {
			up := (f + i*4) % 16
			w, h, k := 3, 2, ash
			if up > 8 {
				w, h, k = 2, 1, smoke
			}
			g.rect(9+x+(up>>2&1), 8-up*6/10, w, h, k)
		}
	}
	return g
}

func round(v float32) int {
	if v < 0 {
		return -int(0.5 - v)
	}
	return int(v + 0.5)
}
