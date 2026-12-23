package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// pane is a shell running in a terminal.
//
// It is named after what runs in it: the shell, as "zsh", or the title a
// running program gave its terminal. The folder follows the name.
type pane struct {
	id    string
	tab   *tab
	term  *terminal.Terminal
	shell string
	// program is the title the running program set, "" for none.
	program *ui.Signal[string]
	// running is whether a command runs, as far as the shell tells: zsh does.
	running *ui.Signal[bool]
	// state is what the running program does, and reports whether it tells
	// so itself rather than by its title.
	state   *ui.Signal[agentState]
	reports bool
	// tool is the name of the program running in it, of those that Relay
	// knows, "" for none. tty is the device of its terminal, 0 until known,
	// which finds it. found is the program found last, since foundAt.
	tool    *ui.Signal[string]
	tty     int32
	found   string
	foundAt time.Time
	// dir is the shell's folder, and branch its Git branch, "" outside of
	// repositories.
	dir, branch *ui.Signal[string]

	// The last title and when it came. A shell's prompt may set one, as
	// "user@host:~", and some set the command's just before it runs.
	title   string
	titleAt time.Time

	find find

	// zoom is the points its text is larger than the settings have it.
	zoom float32
	// view is its view while it shows.
	view ui.Element
}

// layout is how the panes of a tab share the room: a pane, or two layouts
// side by side, or one above the other when vertical. It does not change:
// the tab takes another.
type layout struct {
	pane *pane

	vertical      bool
	first, second *layout
	// percent is the part of the room that first takes.
	percent *ui.Signal[float32]
}

// panes returns the panes of l from its start to its end.
func (l *layout) panes() []*pane {
	if l.pane != nil {
		return []*pane{l.pane}
	}
	return append(l.first.panes(), l.second.panes()...)
}

// with returns l with to in the place of p, or without p when to is nil:
// what p shared its room with takes it.
func (l *layout) with(p *pane, to *layout) *layout {
	if l.pane != nil {
		if l.pane == p {
			return to
		}
		return l
	}
	first, second := l.first.with(p, to), l.second.with(p, to)
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	case first == l.first && second == l.second:
		return l
	}
	return &layout{vertical: l.vertical, first: first, second: second, percent: l.percent}
}

// The least room of a pane, header included, which the handles between them
// keep, and the gap between two.
const (
	paneMinWidth, paneMinHeight = 180, 100
	paneGap                     = cardMargin
)

// room is the least room that l needs.
func (l *layout) room() (width, height float32) {
	if l.pane != nil {
		return paneMinWidth, paneMinHeight
	}
	w1, h1 := l.first.room()
	w2, h2 := l.second.room()
	if l.vertical {
		return max(w1, w2), h1 + paneGap + h2
	}
	return w1 + paneGap + w2, max(h1, h2)
}

// panes returns the panes of t, in their order on the screen.
func (t *tab) panes() []*pane { return t.layout.Peek().panes() }

// split is whether t has more than one pane.
func (t *tab) split() bool { return t.layout.Get().pane == nil }

// busy returns the panes of t that have a command running.
func (t *tab) busy() []*pane {
	return slices.DeleteFunc(t.panes(), func(p *pane) bool { return !p.running.Peek() })
}

// name is what runs in p. An AI tool goes by its own name, whatever title
// it sets.
func (p *pane) name() string {
	tool := toolNamed(p.tool.Get())
	if tool != nil && isAI(tool.name) {
		return tool.shortName()
	}
	if title := p.program.Get(); title != "" {
		return title
	}
	if tool != nil {
		return tool.name
	}
	return p.shell
}

// titled takes a title that the terminal got.
func (p *pane) titled(title string) {
	if dev, ok := strings.CutPrefix(title, ttyTitle); ok {
		if n, err := strconv.ParseInt(dev, 10, 32); err == nil && p.tty == 0 {
			p.tty = int32(n)
		}
		return
	}
	p.title, p.titleAt = strings.TrimSpace(title), time.Now()
	// The title of a prompt says what the name and the folder do. Shells
	// that do not tell when commands run show every title.
	if p.term.ShellStatus().Phase != terminal.ShellIdle {
		p.program.Set(p.title)
	}
}

// phase takes what the shell does now.
func (p *pane) phase(now terminal.ShellPhase) {
	p.running.Set(now == terminal.ShellRunning)
	switch {
	case now == terminal.ShellIdle:
		p.program.Set("")
	case now == terminal.ShellRunning && time.Since(p.titleAt) < 150*time.Millisecond:
		p.program.Set(p.title)
	}
}

// zoomBy makes the pane's text n points larger, or as the settings have it
// for 0.
func (p *pane) zoomBy(n float32) {
	size := float32(current.FontSize)
	if n == 0 {
		p.zoom = 0
	} else {
		p.zoom = min(max(size+p.zoom+n, 8), 48) - size
	}
	p.term.SetFont(p.font(current))
}

// font is the font of v at the pane's zoom.
func (p *pane) font(v settings.Values) terminal.Font {
	f := font(v)
	f.Size = min(max(f.Size+p.zoom, 8), 48)
	return f
}

// newPane starts a shell in dir for a pane of t, or tells the user why it
// can't and returns nil.
func (w *window) newPane(t *tab, dir string) *pane {
	w.next++
	p := &pane{
		id: fmt.Sprint(w.next), tab: t, shell: shellName(loginShell()),
		program: ui.NewSignal(""), running: ui.NewSignal(false), state: ui.NewSignal(agentQuiet), tool: ui.NewSignal(""),
		dir: ui.NewSignal(dir), branch: ui.NewSignal(""), find: newFind(),
	}
	if current.Shell != "" {
		p.shell = shellName(current.Shell)
	}
	o := terminalOptions(current)
	o.Dir = dir
	// The menu's commands, for the keys it does not get: ⌘= is ⌘+ too, and
	// Control-Tab goes through the tabs as in browsers.
	o.OnKey = func(mods ui.Modifiers, key ui.Key) bool {
		switch {
		case key == ui.KeyEqual && mods&^ui.Shift == ui.Super:
			p.zoomBy(1)
		case key == ui.KeyTab && mods == ui.Ctrl:
			w.step(1)
		case key == ui.KeyTab && mods == ui.Ctrl|ui.Shift:
			w.step(-1)
		default:
			return false
		}
		return true
	}
	o.ContextMenu = func(m *ui.Menu) { w.paneMenu(m, p) }
	// The callbacks run on a goroutine of the terminal.
	o.OnTitle = func(title string) {
		w.c.Post(func() {
			p.titled(title)
			if !p.reports && !strings.HasPrefix(title, ttyTitle) {
				w.setState(p, titleState(title))
			}
		})
	}
	o.OnProgramStatus = func(all []terminal.ProgramStatus) {
		w.c.Post(func() {
			p.reports = len(all) > 0
			w.setState(p, reportedState(all))
		})
	}
	o.OnShellStatus = func(st terminal.ShellStatus) {
		// What runs shows at once, not as watchTools looks next: programs
		// take a moment to start, and those over at once don't show.
		if st.Phase == terminal.ShellRunning {
			w.lookIn(40*time.Millisecond, 120*time.Millisecond, 300*time.Millisecond, briefly+100*time.Millisecond)
		} else {
			w.lookIn(0)
		}
		w.c.Post(func() {
			p.phase(st.Phase)
			if st.Phase == terminal.ShellIdle { // the command may have changed them
				p.reports = false
				w.setState(p, agentQuiet)
				w.refreshBranch(p)
				w.refreshUsage()
			}
		})
	}
	o.OnDirChange = func(dir string) {
		w.c.Post(func() {
			p.dir.Set(dir)
			w.refreshBranch(p)
		})
	}
	o.OnSearch = func(st terminal.SearchStatus) { w.c.Post(func() { p.find.status.Set(st) }) }
	o.OnBell = func() { w.c.Post(func() { w.bell(t) }) }
	o.OnNotify = func(title, body string) { w.c.Post(func() { w.notify(p, title, body) }) }
	o.OnExit = func(int) { w.c.Post(func() { w.closePane(p) }) }
	term, err := terminal.New(o)
	if err != nil {
		showError("Relay can’t start "+p.shell, err)
		return nil
	}
	p.term = term
	w.refreshBranch(p)
	return p
}

// splitPane opens a pane beside p, or below it when vertical, with a shell
// in the same folder. The two share p's room.
func (w *window) splitPane(p *pane, vertical bool) {
	if b := p.view.Bounds(); !vertical && b.W < 2*paneMinWidth+paneGap || vertical && b.H+cardHeader < 2*paneMinHeight+paneGap {
		mygo.Shell.Beep() // no room for two
		return
	}
	dir := p.dir.Peek()
	if !isFolder(dir) { // on another computer, or gone
		dir = w.newTabFolder()
	}
	t := p.tab
	added := w.newPane(t, dir)
	if added == nil {
		return
	}
	// Before its view is made, which takes the focus for it.
	t.focus.Set(added)
	t.zoomed.Set(false)
	t.layout.Set(t.layout.Peek().with(p, &layout{
		vertical: vertical, first: &layout{pane: p}, second: &layout{pane: added}, percent: ui.NewSignal[float32](50),
	}))
}

// closePane closes p, and its tab with the last one. The pane beside it
// takes the focus.
func (w *window) closePane(p *pane) {
	t := p.tab
	panes := t.panes()
	i := slices.Index(panes, p)
	if i < 0 || w.find(t.id) == nil {
		return
	}
	if len(panes) == 1 {
		w.closeTab(t.id)
		return
	}
	if t.focus.Peek() == p {
		next := panes[max(i-1, 0)]
		if i == 0 {
			next = panes[1]
		}
		t.focus.Set(next)
		t.zoomed.Set(false)
	}
	left := t.layout.Peek().with(p, nil)
	if left.pane != nil {
		t.zoomed.Set(false)
	}
	t.layout.Set(left)
	p.term.Close()
}

// requestClosePane closes p as the user asks, once they confirm it when a
// command runs in it.
func (w *window) requestClosePane(p *pane) {
	if len(p.tab.panes()) == 1 {
		w.requestClose(p.tab.id)
		return
	}
	if !current.ConfirmClose || !p.running.Peek() {
		w.closePane(p)
		return
	}
	w.confirm("Close this pane?", fmt.Sprintf("“%s” is still running. Closing the pane ends it.", p.name()), "Close Pane", func() { w.closePane(p) })
}

// focusPane gives p the keyboard's focus.
func (w *window) focusPane(p *pane) {
	if slices.Contains(p.tab.panes(), p) {
		p.tab.focus.Set(p)
		p.view.Focus()
	}
}

// stepPane focuses the pane n after the one of t with the focus, around
// the ends.
func (w *window) stepPane(t *tab, n int) {
	panes := t.panes()
	i := slices.Index(panes, t.focus.Peek())
	w.focusPane(panes[(i+n+len(panes))%len(panes)])
}

// place is where a pane is in its tab, whose sides are 1 long.
type place struct {
	p          *pane
	x, y, w, h float32
}

// places returns where the panes of l are, in the part of the tab that r is.
func (l *layout) places(r place) []place {
	if l.pane != nil {
		r.p = l.pane
		return []place{r}
	}
	a, b, part := r, r, l.percent.Peek()/100
	if l.vertical {
		a.h = r.h * part
		b.y, b.h = r.y+a.h, r.h-a.h
	} else {
		a.w = r.w * part
		b.x, b.w = r.x+a.w, r.w-a.w
	}
	return append(l.first.places(a), l.second.places(b)...)
}

// The ways to go from a pane.
type direction uint8

const (
	toLeft direction = iota
	toRight
	above
	below
)

// turned is r as it is when d is to the right.
func (r place) turned(d direction) place {
	if d == above || d == below {
		r.x, r.y, r.w, r.h = r.y, r.x, r.h, r.w
	}
	if d == toLeft || d == above {
		r.x = 1 - r.x - r.w
	}
	return r
}

// focusToward focuses the pane beside the focused one of t in direction d:
// the nearest, and of those the one whose middle is nearest to its own.
func (w *window) focusToward(t *tab, d direction) {
	const near = 0.001
	all := t.layout.Peek().places(place{w: 1, h: 1})
	i := slices.IndexFunc(all, func(r place) bool { return r.p == t.focus.Peek() })
	if i < 0 {
		return
	}
	from := all[i].turned(d)
	var to *pane
	var far, aside float32
	for _, r := range all {
		r = r.turned(d)
		gap := r.x - (from.x + from.w)
		if gap < -near || r.y >= from.y+from.h-near || r.y+r.h <= from.y+near {
			continue // behind it, or not beside it
		}
		off := r.y + r.h/2 - (from.y + from.h/2)
		off = max(off, -off)
		if to == nil || gap < far-near || gap < far+near && off < aside {
			to, far, aside = r.p, gap, off
		}
	}
	if to != nil {
		w.focusPane(to)
	}
}

// restartPane starts a new shell in the place of p, in the same folder, once
// the user confirms it when a command runs.
func (w *window) restartPane(p *pane) {
	restart := func() {
		t := p.tab
		if w.find(t.id) == nil || !slices.Contains(t.panes(), p) {
			return // closed meanwhile
		}
		dir := p.dir.Peek()
		if !isFolder(dir) {
			dir = w.newTabFolder()
		}
		added := w.newPane(t, dir)
		if added == nil {
			return
		}
		if p.zoom != 0 {
			added.zoom = p.zoom
			added.term.SetFont(added.font(current))
		}
		if t.focus.Peek() == p {
			t.focus.Set(added)
		}
		t.layout.Set(t.layout.Peek().with(p, &layout{pane: added}))
		p.term.Close()
	}
	if !current.ConfirmClose || !p.running.Peek() {
		restart()
		return
	}
	w.confirm("Restart this pane?", fmt.Sprintf("“%s” is still running. Restarting the pane ends it.", p.name()), "Restart Pane", restart)
}

// zoomPane has the focused pane of t take all the room, or shows the others
// again.
func (t *tab) zoomPane() { t.zoomed.Set(!t.zoomed.Peek() && len(t.panes()) > 1) }

// zoomLabel names what zoomPane does.
func zoomLabel(zoomed bool) string {
	if zoomed {
		return "Show All Panes"
	}
	return "Zoom Pane"
}

// focusTerminal gives the keyboard's focus to the terminal shown.
func (w *window) focusTerminal() {
	if t := w.find(w.selected.Peek()); t != nil {
		t.focus.Peek().view.Focus()
	}
}

// paneMenu adds the commands of p to its terminal's context menu.
func (w *window) paneMenu(m *ui.Menu, p *pane) {
	m.Separator()
	m.Item("Split Right").OnClick(func() { w.splitPane(p, false) })
	m.Item("Split Down").OnClick(func() { w.splitPane(p, true) })
	m.Item("Restart Pane").OnClick(func() { w.restartPane(p) })
	if t := p.tab; len(t.panes()) > 1 {
		m.Item(zoomLabel(t.zoomed.Peek())).OnClick(func() {
			w.focusPane(p)
			t.zoomPane()
		})
		m.Separator()
		m.Item("Close Pane").OnClick(func() { w.requestClosePane(p) })
	}
}

// panesView makes the panes of t, each in a card of its own, or the focused
// one alone while zoomed.
func (w *window) panesView(t *tab) {
	type shown struct {
		all    *layout
		zoomed *pane
	}
	// The width they share once the sidebar rests.
	room := func() float32 {
		width := w.c.Size().Get().Width - 2*cardMargin
		if w.sidebar.Get() {
			width -= w.sidebarSize()
		}
		return width
	}
	ui.DynamicOn(func() shown {
		if t.zoomed.Get() {
			return shown{zoomed: t.focus.Get()}
		}
		return shown{all: t.layout.Get()}
	}, func(v shown) {
		if v.zoomed != nil {
			w.paneView(v.zoomed, room)
			return
		}
		w.layoutView(v.all, room)
	})
}

// shareOf is how much of room, of two panes and the gap between them, the
// first takes for percent of it. Each keeps the least that it needs.
func shareOf(percent, room, least1, least2 float32) float32 {
	room -= paneGap
	return max(min(room*percent/100, room-least2), least1)
}

// layoutView makes the panes of l, which take room of the window's width.
func (w *window) layoutView(l *layout, room func() float32) {
	if l.pane != nil {
		w.paneView(l.pane, room)
		return
	}
	w1, h1 := l.first.room()
	w2, h2 := l.second.room()
	least1, least2, box := w1, w2, ui.Row()
	if l.vertical {
		least1, least2, box = h1, h2, ui.Column()
	}
	side := func(in *layout, least float32, part, room func() float32) {
		size := s.Of(s.Width(0), s.MinWidth(least), s.Height(s.Fill))
		if l.vertical {
			size = s.Of(s.Height(0), s.MinHeight(least), s.Width(s.Fill))
		}
		ui.Column().Style(size, s.Dynamic(func() s.Attr { return s.Grow(part()) })).Children(func() { w.layoutView(in, room) })
	}
	room1, room2 := room, room
	if !l.vertical {
		room1 = func() float32 { return shareOf(l.percent.Get(), room(), least1, least2) }
		room2 = func() float32 { return room() - paneGap - room1() }
	}
	box.Style(fill, s.Gap(0)).Children(func() {
		side(l.first, least1, l.percent.Get, room1)
		var total, from float32
		h := w.handleView(handle{
			label: "Divider", vertical: l.vertical,
			start: func() {
				total = box.Bounds().W
				if l.vertical {
					total = box.Bounds().H
				}
				from = shareOf(l.percent.Peek(), total, least1, least2)
			},
			move: func(by float32) {
				if total-paneGap < least1+least2 {
					return // no room to share otherwise
				}
				l.percent.Set(max(min(from+by, total-paneGap-least2), least1) / (total - paneGap) * 100)
			},
			reset: func() { l.percent.Set(50) },
		})
		// It takes the gap, and over the cards a little more to grab.
		const reach = 4
		if l.vertical {
			h.Style(s.Height(paneGap+2*reach), s.Width(s.Fill), s.Margin(-reach, 0, -reach, 0), s.ZIndex(1))
		} else {
			h.Style(s.Width(paneGap+2*reach), s.Height(s.Fill), s.Margin(0, -reach, 0, -reach), s.ZIndex(1))
		}
		side(l.second, least2, func() float32 { return 100 - l.percent.Get() }, room2)
	})
}

// paneView makes the card of p, room wide: its header, and its terminal with
// the find bar.
func (w *window) paneView(p *pane, room func() float32) {
	over := ui.NewSignal(false)
	w.card(func() {
		w.paneHeader(p, over, room)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Height(s.Fill), s.NoShrink(true), s.Dynamic(func() s.Attr {
				if w.sliding.Get() {
					return s.Width(max(room()-2, 0)) // the card's borders
				}
				return s.Width(s.Fill)
			})).Children(func() {
				w.terminalView(p)
				ui.Show(p.find.open, func() { w.findBar(p) })
			})
		})
	}).OnHover(func(in bool) { over.Set(in) })
}

// leads is whether p is the first of the panes that t shows, whose header
// begins under the window's buttons while the sidebar is hidden.
func (t *tab) leads(p *pane) bool { return t.zoomed.Get() || t.layout.Get().panes()[0] == p }

// paneHeader makes the header of p's card: what runs in it, and the buttons
// that split it, zoom it and close it. Beside others, they show on the
// focused pane and under the pointer. A card of room too narrow for all has
// those that close and zoom it, or none.
func (w *window) paneHeader(p *pane, over *ui.Signal[bool], room func() float32) {
	t := p.tab
	fits := func(buttons float32) bool {
		left := room() - 2 - 16 - headerInset - 22 // with its icon
		if !w.sidebar.Get() && t.leads(p) {
			left -= w.cardLead()
		}
		return left >= buttons*(32+2)
	}
	focused := func() bool { return !t.split() || t.focus.Get() == p }
	name := func() string {
		if !t.split() {
			return t.name()
		}
		return p.name()
	}
	w.cardHeaderView(func() bool { return t.leads(p) }, func() {
		title := ui.Row().Style(s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Dynamic(func() s.Attr {
			if focused() {
				return s.TextColor(w.look().primary)
			}
			return s.TextColor(w.look().tertiary)
		})).Children(func() {
			drawIcon(p.icon, 16)
			w.cutTooltip(w.label(name, p.dir.Get, shortPath), func() string {
				if dir := p.dir.Get(); dir != "" && w.prefs.Get().ShowFolder {
					return name() + "\n" + shortPath(dir)
				}
				return name()
			})
			ui.Show(func() bool { return p.branch.Get() != "" }, func() { w.branchView(p) })
		})
		if t.layout.Peek().pane == nil {
			// The rest of the header drags the window.
			title.KeepFocus().OnClick(func() { w.focusPane(p) })
		}
		ui.Box().Style(s.Grow(1))
		ui.Show(func() bool { return focused() || over.Get() }, func() {
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool { return fits(4) || !t.split() }, func() {
					w.iconButton(splitRightIcon, always("Split Right"), "⌘D", func() { w.splitPane(p, false) })
					w.iconButton(splitDownIcon, always("Split Down"), "⇧⌘D", func() { w.splitPane(p, true) })
				})
				ui.Show(func() bool { return t.split() && fits(2) }, func() {
					w.changingButton(func() *ui.SVG {
						if t.zoomed.Get() {
							return unzoomIcon
						}
						return zoomIcon
					}, func() string { return zoomLabel(t.zoomed.Get()) }, "⇧⌘↩", func() {
						w.focusPane(p)
						t.zoomPane()
					})
					w.iconButton(closeIcon, always("Close Pane"), "⌘W", func() { w.requestClosePane(p) })
				})
			})
		})
	})
}

// terminalView is p's within paneView. Beside others, those without the
// focus step back.
func (w *window) terminalView(p *pane) {
	t := p.tab
	p.view = terminal.View(p.term).Style(fill, s.Dynamic(func() s.Attr {
		if t.split() && t.focus.Get() != p {
			return s.Opacity(0.6)
		}
		return s.Opacity(1)
	}))
	ui.Watch(p.view.Focused, func(on, _ bool) {
		if on {
			t.focus.Set(p)
		}
	})
	if t.focus.Peek() == p {
		p.view.Focus()
	}
}
