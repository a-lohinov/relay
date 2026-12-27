package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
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
	// agentFailed is one that an error stopped.
	agentFailed
	// agentBlocked is one that needs an answer to go on.
	agentBlocked
)

// report is what a program tells of its work.
type report struct {
	state agentState
	// kind is what a blocked one needs: "permission", "question", "auth" or
	// "" when it does not say.
	kind string
	// text is its own words, "" for none.
	text string
	// progress is how much of its work is done, in percent, and unknown when
	// it does not say.
	progress int
}

// unknown is the progress of work that tells none.
const unknown = -1

// idleReport is that of a program that tells nothing.
var idleReport = report{progress: unknown}

// reported is what programs report by themselves (OSC 7501), as Claude Code
// and Codex do: the one of their jobs that needs the user most, and of those
// alike the first that has something to say.
func reported(all []terminal.ProgramStatus) report {
	out := idleReport
	for _, st := range all {
		r := report{text: oneLine(st.Message), progress: unknown}
		if r.text == "" {
			r.text = oneLine(st.Title)
		}
		switch st.State {
		case terminal.ProgramBlocked:
			r.state, r.kind = agentBlocked, st.Kind
		case terminal.ProgramError:
			r.state = agentFailed
		case terminal.ProgramWorking:
			r.state = agentWorking
		}
		if st.HasProgress {
			r.progress = st.Progress
		}
		if r.state > out.state || r.state == out.state && out.text == "" && (r.text != "" || out.progress == unknown) {
			out = r
		}
	}
	return out
}

// oneLine is text that a program sent as a line of its own, without the
// characters that show nothing, or that turn the text around them.
func oneLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Cc) && r != '\u200d' { // which joins emoji
			return -1
		}
		return r
	}, strings.Join(strings.Fields(text), " "))
	if line := []rune(text); len(line) > 200 {
		return string(line[:199]) + "…"
	}
	return text
}

// asks is what a blocked program needs, as its session's row says it: in a
// word before its own, which have little room.
func (r report) asks() string {
	short := r.text != ""
	switch {
	case r.kind == "permission" && short:
		return "Permission"
	case r.kind == "permission":
		return "Asks permission"
	case r.kind == "question" && short:
		return "Question"
	case r.kind == "question":
		return "Asks a question"
	case r.kind == "auth" && short:
		return "Sign-in"
	case r.kind == "auth":
		return "Needs you to sign in"
	case short:
		return "Waiting"
	}
	return "Needs your answer"
}

// String is what the row of r's session says under its name, "" for nothing
// that its mark does not show already.
func (r report) String() string {
	said := ""
	switch r.state {
	case agentBlocked:
		said = r.asks()
	case agentFailed:
		said = "Error"
	case agentWorking:
		if r.progress != unknown {
			said = fmt.Sprintf("%d%%", r.progress)
			if r.text != "" {
				return said + "  " + r.text // it comes first, not to be cut
			}
		}
		if said == "" {
			return r.text
		}
	default:
		return ""
	}
	if r.text != "" {
		said += ": " + r.text
	}
	return said
}

// titleState is the state that a title starts with, for programs that report
// none: a spinner while they work, in Braille or of half circles as Claude
// Code's, or Gemini CLI's signs.
func titleState(title string) agentState {
	switch r, _ := utf8.DecodeRuneInString(strings.TrimSpace(title)); {
	case r > 0x2800 && r <= 0x28ff, r >= '◐' && r <= '◓', r == '✦':
		return agentWorking
	case r == '✋':
		return agentBlocked
	}
	return agentQuiet
}

// setReport takes what the program in p does now. Work that ends, or stops
// for an answer or an error, marks its tab until the user sees it, and tells
// them of it.
func (w *window) setReport(p *pane, now report) {
	before := p.report.Peek()
	if before == now {
		return
	}
	p.report.Set(now)
	if before.state == now.state {
		return
	}
	at := time.Now()
	if now.state == agentWorking && before.state != agentBlocked {
		p.worked = at
		w.followCodex(p, at)
	}
	p.since = at
	if now.state == agentWorking {
		p.since = p.worked
	}
	p.changes++
	p.agentNote = nil
	if now.state == agentWorking || now.state == agentQuiet && before.state != agentWorking || !w.away(p) {
		return
	}
	p.tab.unread.Set(true)
	// In a moment: agents rest between two steps, and some notify by
	// themselves.
	change := p.changes
	time.AfterFunc(agentSettles, func() {
		w.c.Post(func() {
			if p.changes == change && !p.told.After(at.Add(-agentSettles)) {
				w.tellOfAgent(p)
			}
		})
	})
}

// agentSettles is how long an agent stays as it is before a notification says
// so.
const agentSettles = time.Second

// tellOfAgent shows a notification of what the program in p came to.
func (w *window) tellOfAgent(p *pane) {
	if w.closed || w.find(p.tab.id) == nil || !slices.Contains(p.tab.panes(), p) || !current.AgentNotifications || !w.away(p) {
		return
	}
	p.agentNote = w.tell(p, agentNotification(p.name(), p.report.Peek(), p.tab.place()))
}

// agentNotification says what the agent of name came to, in the session at
// place.
func agentNotification(name string, r report, place string) mygo.NotificationOptions {
	title := name + " finished"
	switch r.state {
	case agentFailed:
		title = name + " stopped with an error"
	case agentBlocked:
		switch r.kind {
		case "permission":
			title = name + " asks permission"
		case "question":
			title = name + " has a question"
		case "auth":
			title = name + " needs you to sign in"
		default:
			title = name + " needs your answer"
		}
	}
	if r.text == "" {
		return mygo.NotificationOptions{Title: title, Body: place}
	}
	return mygo.NotificationOptions{Title: title, Subtitle: place, Body: r.text}
}

// place is what a notification calls t: its name, or its folder.
func (t *tab) place() string {
	if name := t.custom.Peek(); name != "" {
		return name
	}
	return shortPath(t.dir())
}

// report is that of the pane of t that needs the user most.
func (t *tab) report() report {
	out := idleReport
	for i, p := range t.layout.Get().panes() {
		if r := p.report.Get(); i == 0 || r.state > out.state {
			out = r
		}
	}
	return out
}

// needsUser is whether t waits for the user: for an answer, or to be seen.
func (t *tab) needsUser() bool { return t.report().state == agentBlocked || t.unread.Get() }

// waiting is how many tabs of w wait for the user, but the muted ones.
func (w *window) waiting() int {
	n := 0
	for _, t := range w.tabs.Get() {
		if !t.muted.Get() && t.needsUser() {
			n++
		}
	}
	return n
}

// updateBadge shows on the Dock icon how many tabs of all the windows wait.
func updateBadge() {
	n := 0
	if current.DockBadge {
		for _, w := range windows {
			n += w.waits
		}
	}
	mygo.App.SetBadgeCount(n)
}

// mark is what a row of the sidebar shows at its end.
type mark uint8

const (
	markNone mark = iota
	markWorking
	markUnread
	markFailed
	markBlocked
)

func (m mark) String() string {
	switch m {
	case markWorking:
		return "Working"
	case markUnread:
		return "Unread"
	case markFailed:
		return "Error"
	case markBlocked:
		return "Needs your answer"
	}
	return ""
}

// said is what t's state is in words: its program's, or what its mark means.
func (t *tab) said() string {
	if said := t.report().String(); said != "" {
		return said
	}
	return t.mark().String()
}

// mark is what t's row shows.
func (t *tab) mark() mark {
	state := t.report().state
	switch {
	case state == agentBlocked:
		return markBlocked
	case state == agentFailed:
		return markFailed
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
// under the pointer.
func (w *window) markView(of func() mark, progress func() int) {
	ui.DynamicOn(of, func(m mark) {
		if m == markNone {
			return
		}
		ui.Row().Label(m.String()).Style(
			s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.GroupHover(s.Opacity(0)), appear,
		).Children(func() {
			percent := unknown
			box := ui.Box().Style(s.Width(markSize), s.Height(markSize)).Draw(func(p *ui.Painter, r ui.Rect) { drawMark(p, r, m, percent, w.look()) })
			ui.Effect(func() {
				percent = progress()
				box.Repaint()
			})
		})
	})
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
