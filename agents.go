package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stage is where an agent is, as the list of them all is divided.
type stage uint8

const (
	// stageWaits is of those that wait for the user: for an answer, or for
	// what they did to be seen.
	stageWaits stage = iota
	stageWorks
	stageIdles
)

// String is the title over the agents of g.
func (g stage) String() string {
	return [...]string{stageWaits: "Waiting for You", stageWorks: "Working", stageIdles: "Idle"}[g]
}

// agentRow is an agent as the list shows it.
type agentRow struct {
	pane *pane
	// id is of the pane, among those of all the windows.
	id string
	// place is the name of its tab, or its folder.
	name, place string
	icon        *ui.SVG
	stage       stage
	mark        mark
	mood        mood
	// said is what it is at, in its words or Relay's.
	said string
	// since is when that began.
	since time.Time
}

// agentRow is p as the list of agents shows it, false when none runs there.
func (p *pane) agentRow() (agentRow, bool) {
	tool := toolNamed(p.tool.Peek())
	if tool == nil || !isAI(tool.name) {
		return agentRow{}, false
	}
	r, place := p.report.Peek(), p.tab.custom.Peek()
	if place == "" {
		place = folderName(p.dir.Peek())
	}
	a := agentRow{
		pane: p, id: fmt.Sprintf("%p", p), name: tool.shortName(), place: place, icon: tool.icon(),
		stage: stageIdles, mood: moodAwake, said: r.String(), since: p.since,
	}
	if a.since.IsZero() {
		a.since = p.foundAt // it did nothing yet
	}
	switch {
	case r.state == agentBlocked:
		a.stage, a.mark, a.mood = stageWaits, markBlocked, moodAlert
	case r.state == agentFailed:
		a.stage, a.mark, a.mood = stageWaits, markFailed, moodFailed
	case r.state == agentWorking:
		a.stage, a.mark, a.mood = stageWorks, markWorking, moodWorking
		if a.said == "" {
			a.said = "Working"
		}
	case p.tab.unread.Peek() && !p.worked.IsZero():
		a.stage, a.mark, a.mood, a.said = stageWaits, markUnread, moodDone, "Finished"
	default:
		a.said = "Idle"
	}
	return a, true
}

// agentRows are the agents of the windows: those that wait for the user first,
// the longest ones on top, and then those that rest, the last to stop first.
func agentRows(of []*window) []agentRow {
	var out []agentRow
	for _, w := range of {
		for _, t := range w.tabs.Peek() {
			for _, p := range t.panes() {
				if a, ok := p.agentRow(); ok {
					out = append(out, a)
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b agentRow) int {
		since := a.since.Compare(b.since)
		if a.stage == stageIdles {
			since = -since
		}
		return cmp.Or(cmp.Compare(a.stage, b.stage), since, strings.Compare(a.id, b.id))
	})
	return out
}

// allWindows are the open windows, and w, which is not among them in tests.
func allWindows(w *window) []*window {
	var out []*window
	for _, o := range windows {
		out = append(out, o)
	}
	if w != nil && !w.closed && !slices.Contains(out, w) {
		out = append(out, w)
	}
	return out
}

// refreshAgents has the list of agents, while w shows it, and the menu bar's
// icon say what they do now.
func (w *window) refreshAgents(now time.Time) {
	rows := agentRows(allWindows(w))
	if w.overview.Peek() {
		w.agents.Set(rows)
		w.clock.Set(now)
	}
	if w.win != nil {
		updateTray(rows, now)
	}
}

// showAgents shows the list of agents, or closes it.
func (w *window) showAgents() {
	if !w.overview.Peek() {
		w.agents.Set(agentRows(allWindows(w)))
		w.clock.Set(time.Now())
	}
	w.overview.Set(!w.overview.Peek())
}

// showAgents shows the list of agents in the window used last, or closes it
// there unless it is to stay.
func showAgents(stay bool) {
	w := lastWindow()
	w.win.Show()
	w.win.Focus()
	w.win.Update(func() {
		if !stay || !w.overview.Peek() {
			w.showAgents()
		}
	})
}

// reveal shows p, its window in front of the others.
func (p *pane) reveal() {
	w := p.owner
	show := func() {
		if w.find(p.tab.id) != nil && slices.Contains(p.tab.panes(), p) {
			w.show(p.tab)
			w.focusPane(p)
		}
	}
	if w.win == nil { // in tests
		show()
		return
	}
	if w.closed {
		return
	}
	w.win.Show()
	w.win.Focus()
	w.win.Update(show)
}

// tally is how many agents wait and work, "" for none.
func tally(rows []agentRow) string {
	var n [3]int
	for _, a := range rows {
		n[a.stage]++
	}
	var parts []string
	for g, word := range []string{stageWaits: "waiting", stageWorks: "working"} {
		if n[g] > 0 {
			parts = append(parts, fmt.Sprint(n[g], " ", word))
		}
	}
	return strings.Join(parts, ", ")
}

const agentRowHeight = 48

// agentsView makes the list of the agents in all the windows: what each does,
// and for how long. A click on one, or Return, shows it.
func (w *window) agentsView() {
	ui.DialogBase(w.overview, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.Padding(72, 16, 16, 16))
		panel.Label("Agents").Style(raise,
			s.Width(paletteWidth), s.MaxWidth(s.Percent(100)), s.Radius(paletteRadius), s.BorderWidth(1), s.Overflow(s.Clip),
			s.BorderColor(raisedBorder), s.Background(frameColor),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.6))}),
			s.Direction(s.Vertical), s.Gap(0), s.Padding(paletteFrame, paletteFrame, 0, paletteFrame),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Radius(sheetRadius), s.BorderWidth(1), s.BorderColor(raisedBorder), s.Background(raisedColor), s.Overflow(s.Clip), s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Padding(0, 16, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text("Agents").Role(ui.RoleHeading).Level(1).Style(s.Grow(1), s.SingleLine(true), s.FontSize(15), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorPrimary))
				ui.Text(func() string { return tally(w.agents.Get()) }).Style(s.SingleLine(true), s.FontSize(13), s.FixedLineHeight(20), s.FontFeatures("tnum"), s.TextColor(colorTertiary))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(raisedBorder))
			w.agentList()
		})
		ui.Row().AccessHidden(true).Style(
			s.Width(s.Fill), s.Height(40), s.Padding(0, 8, 0, 13), s.Gap(6), s.Align(s.Center), s.Justify(s.End), s.NoShrink(true),
			s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorTertiary),
		).Children(func() {
			ui.Show(func() bool { return len(w.agents.Get()) > 0 }, func() {
				ui.Row().Style(s.Gap(6), s.Margin(0, 6, 0, 0), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text("Show")
					keycaps("↩")
				})
			})
			ui.Text("Close")
			keycaps("esc")
		})
	})
}

// agentList makes the rows of agentsView, under the titles of their stages.
func (w *window) agentList() {
	ui.Show(func() bool { return len(w.agents.Get()) == 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(28, 24, 32, 24), s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			drawProgram(func() *ui.SVG { return terminalIcon }, func() mood { return moodAsleep })
			ui.Text("No agents are running").Style(s.Margin(8, 0, 0, 0), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorPrimary))
			ui.Text("Start one in a tab, such as claude or codex, to see it here.").Style(s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorTertiary))
		})
	})
	ui.Show(func() bool { return len(w.agents.Get()) > 0 }, func() {
		// The titles are among the rows, by the names of their stages.
		lines := func() []string {
			var out []string
			for i, a := range w.agents.Get() {
				if i == 0 || w.agents.Get()[i-1].stage != a.stage {
					out = append(out, a.stage.String())
				}
				out = append(out, a.id)
			}
			return out
		}
		first := true
		ui.Column().Role(ui.RoleList).Label("Agents").FocusGroup(ui.Vertical).Style(
			s.Width(s.Fill), s.Padding(8), s.Gap(paletteGap), s.Overflow(s.Scroll), s.MaxHeight(420),
		).Children(func() {
			ui.For(lines, func(line string) string { return line }, func(line string) {
				i := slices.IndexFunc(w.agents.Peek(), func(a agentRow) bool { return a.id == line })
				if i < 0 {
					ui.Text(line).Role(ui.RoleHeading).Level(2).Style(s.Padding(6, 8, 4, 8), s.NoShrink(true), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(colorTertiary))
					return
				}
				row := w.agentItem(w.agents.Peek()[i])
				if first {
					first = false
					row.Focus(ui.FocusOptions{FocusVisible: true})
				}
			})
		})
	})
}

// agentItem makes the row of an agent, which follows it.
func (w *window) agentItem(last agentRow) ui.Element {
	now := ui.NewMemo(func() agentRow {
		for _, a := range w.agents.Get() {
			if a.id == last.id {
				last = a
			}
		}
		return last
	})
	took := func() string { return shortTime(max(w.clock.Get().Sub(now.Get().since), 0)) }
	row := ui.ButtonBase().Label(func() string {
		a := now.Get()
		return spoken(a.name, a.place, a.said, took())
	}).FocusRingOffset(-1).Style(
		s.Width(s.Fill), s.Height(agentRowHeight), s.Padding(0, 10, 0, 8), s.Gap(8), s.Radius(sheetRadius-1-8), s.Align(s.Center), s.Direction(s.Horizontal), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorPrimary), s.Hover(s.Background(glassHover)),
	).OnClick(func() {
		w.overview.Set(false)
		// Once the list has given the focus back.
		w.c.Post(last.pane.reveal)
	})
	return row.Children(func() {
		drawProgram(func() *ui.SVG { return now.Get().icon }, func() mood { return now.Get().mood })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
			ui.Spans(func() []ui.Span {
				a := now.Get()
				return []ui.Span{{Text: a.name}, {Text: "  " + a.place, Style: s.Of(s.FontWeight(s.Regular), s.TextColor(colorTertiary))}}
			}).Style(s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true)).HitTest(func(_, _ float32, _ ui.Rect) bool { return false })
			ui.Text(func() string { return now.Get().said }).Style(s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Regular), s.FixedLineHeight(16), s.FontFeatures("tnum"), s.Dynamic(func() s.Attr {
				switch now.Get().mark {
				case markBlocked:
					return s.TextColor(colorNeeds)
				case markFailed:
					return s.TextColor(colorFailed)
				case markUnread:
					return s.TextColor(colorDone)
				}
				return s.TextColor(colorTertiary)
			}))
		})
		ui.Text(took).Style(s.NoShrink(true), s.SingleLine(true), s.FontWeight(s.Regular), s.FontFeatures("tnum"), s.TextColor(colorSecondary))
		ui.Row().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(func() mark { return now.Get().mark }, func(m mark) {
				if m == markNone {
					return
				}
				percent := unknown
				box := ui.Box().Style(s.Width(markSize), s.Height(markSize)).Draw(func(p *ui.Painter, r ui.Rect) { drawMark(p, r, m, percent, w.look()) })
				ui.Effect(func() {
					now.Get()
					percent = last.pane.report.Peek().progress
					box.Repaint()
				})
			})
		})
	})
}
