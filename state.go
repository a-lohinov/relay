package main

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// agentState is what the program in a pane does, as far as it tells.
type agentState uint8

const (
	// agentQuiet is one that waits for its next task, or tells nothing.
	agentQuiet agentState = iota
	agentWorking
	// agentBlocked is one that needs an answer to go on.
	agentBlocked
)

// reportedState is the state that programs report by themselves (OSC 7501),
// as Claude Code and Codex do: the one that needs the user most.
func reportedState(all []terminal.ProgramStatus) agentState {
	state := agentQuiet
	for _, st := range all {
		switch st.State {
		case terminal.ProgramBlocked:
			return agentBlocked
		case terminal.ProgramWorking:
			state = agentWorking
		}
	}
	return state
}

// titleState is the state that a title starts with, for programs that report
// none: a spinner in Braille while they work, or Gemini CLI's signs.
func titleState(title string) agentState {
	switch r, _ := utf8.DecodeRuneInString(strings.TrimSpace(title)); {
	case r > 0x2800 && r <= 0x28ff, r == '✦':
		return agentWorking
	case r == '✋':
		return agentBlocked
	}
	return agentQuiet
}

// setState takes what the program in p does now. Work that ends, or stops
// for an answer, marks its tab until the user sees it.
func (w *window) setState(p *pane, now agentState) {
	before := p.state.Peek()
	if before == now {
		return
	}
	p.state.Set(now)
	if t := p.tab; before == agentWorking && !t.muted.Peek() && !w.seen(t) {
		t.unread.Set(true)
	}
}

// state is that of the pane of t that needs the user most.
func (t *tab) state() agentState {
	state := agentQuiet
	for _, p := range t.layout.Get().panes() {
		state = max(state, p.state.Get())
	}
	return state
}

// mark is what a row of the sidebar shows at its end.
type mark uint8

const (
	markNone mark = iota
	markWorking
	markUnread
	markBlocked
)

func (m mark) String() string {
	switch m {
	case markWorking:
		return "Working"
	case markUnread:
		return "Unread"
	case markBlocked:
		return "Needs your answer"
	}
	return ""
}

// mark is what t's row shows.
func (t *tab) mark() mark {
	state := t.state()
	switch {
	case state == agentBlocked:
		return markBlocked
	case t.unread.Get():
		return markUnread
	case state == agentWorking:
		return markWorking
	}
	return markNone
}

// mark is what g's title shows while its tabs are hidden: the mark of the
// one that needs the user most.
func (w *window) groupMark(g *group) mark {
	if g.open.Get() {
		return markNone
	}
	m := markNone
	for _, t := range tabsIn(w.tabs.Get(), g) {
		m = max(m, t.mark())
	}
	return m
}

// markView makes the mark at the end of a row, whose buttons take its place
// under the pointer. Each has a shape of its own: a turning ring, a dot, and
// a badge with an exclamation mark.
func (w *window) markView(of func() mark) {
	ui.DynamicOn(of, func(m mark) {
		if m == markNone {
			return
		}
		ui.Row().Label(m.String()).Style(
			s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.GroupHover(s.Collapse(true)),
		).Children(func() {
			switch m {
			case markWorking:
				ui.Box().Style(s.Width(12), s.Height(12)).Draw(w.drawWorking)
			case markUnread:
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(100), s.Background(s.Palette.Accent))
			case markBlocked:
				ui.Row().Style(s.Width(14), s.Height(14), s.Radius(100), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent)).Children(func() {
					ui.Text("!").Style(s.FontSize(10), s.FontWeight(s.Bold), s.FixedLineHeight(14), s.TextColor(s.Palette.AccentText))
				})
			}
		})
	})
}

// drawWorking draws a ring whose arc goes around, or rests when the user asks
// macOS for less motion.
func (w *window) drawWorking(p *ui.Painter, r ui.Rect) {
	lk := w.look()
	from := 0.0
	if !p.ReduceMotion() {
		p.AnimationFrameRate(20)
		from = float64(p.Now().UnixMilli()%1200) / 1200
	}
	drawRing(p, r, 1.5, from, 0.3, lk.outline, lk.secondary)
}

// drawRing draws a ring in r, and over it the arc that starts at from and is
// long, both in turns from the top.
func drawRing(p *ui.Painter, r ui.Rect, width float32, from, long float64, track, ink s.Color) {
	cx, cy, radius := r.X+r.W/2, r.Y+r.H/2, r.W/2-width
	var ring ui.Path
	ring.Circle(cx, cy, radius)
	p.StrokePath(&ring, width, track)
	if long <= 0 {
		return
	}
	var arc ui.Path
	n := max(int(long*48), 1)
	for i := range n + 1 {
		a := 2*math.Pi*(from+long*float64(i)/float64(n)) - math.Pi/2
		x, y := cx+radius*float32(math.Cos(a)), cy+radius*float32(math.Sin(a))
		if i == 0 {
			arc.MoveTo(x, y)
		} else {
			arc.LineTo(x, y)
		}
	}
	p.StrokePath(&arc, width, ink)
}
