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

// The least room of a pane, which the dividers keep.
const paneMinWidth, paneMinHeight = 120, 56

// room is the least room that l needs.
func (l *layout) room() (width, height float32) {
	if l.pane != nil {
		return paneMinWidth, paneMinHeight
	}
	w1, h1 := l.first.room()
	w2, h2 := l.second.room()
	if l.vertical {
		return max(w1, w2), h1 + 1 + h2
	}
	return w1 + 1 + w2, max(h1, h2)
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
		program: ui.NewSignal(""), running: ui.NewSignal(false), tool: ui.NewSignal(""),
		dir: ui.NewSignal(dir), branch: ui.NewSignal(""), find: newFind(),
	}
	if current.Shell != "" {
		p.shell = shellName(current.Shell)
	}
	o := terminalOptions(current)
	o.Dir = dir
	// The menu's commands, for the keys it does not get: ⌘= is ⌘+ too.
	o.OnKey = func(mods ui.Modifiers, key ui.Key) bool {
		if key == ui.KeyEqual && mods&^ui.Shift == ui.Super {
			p.zoomBy(1)
			return true
		}
		return false
	}
	o.ContextMenu = func(m *ui.Menu) { w.paneMenu(m, p) }
	// The callbacks run on a goroutine of the terminal.
	o.OnTitle = func(title string) { w.c.Post(func() { p.titled(title) }) }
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
	if cols, rows := p.term.Size(); !vertical && cols < 24 || vertical && rows < 6 {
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
	if t := p.tab; len(t.panes()) > 1 {
		m.Item(zoomLabel(t.zoomed.Peek())).OnClick(func() {
			w.focusPane(p)
			t.zoomPane()
		})
		m.Separator()
		m.Item("Close Pane").OnClick(func() { w.requestClosePane(p) })
	}
}

// panesView makes the panes of t, or the focused one alone while zoomed.
func (w *window) panesView(t *tab) {
	type shown struct {
		all    *layout
		zoomed *pane
	}
	ui.DynamicOn(func() shown {
		if t.zoomed.Get() {
			return shown{zoomed: t.focus.Get()}
		}
		return shown{all: t.layout.Get()}
	}, func(v shown) {
		if v.zoomed != nil {
			w.paneView(v.zoomed)
			return
		}
		w.layoutView(v.all)
	})
}

func (w *window) layoutView(l *layout) {
	if l.pane != nil {
		w.paneView(l.pane)
		return
	}
	first, second := func() { w.layoutView(l.first) }, func() { w.layoutView(l.second) }
	w1, h1 := l.first.room()
	w2, h2 := l.second.room()
	split, limits := ui.SplitPercent, ui.SplitLimits{FirstMin: w1, SecondMin: w2}
	if l.vertical {
		split, limits = ui.SplitVerticalPercent, ui.SplitLimits{FirstMin: h1, SecondMin: h2}
	}
	split(l.percent, first, second).Reset(50).Limits(limits).Style(fill)
	// The divider takes the focus as the pointer drags it: what is typed
	// next is the terminal's.
	ui.Watch(l.percent.Get, func(_, before float32) {
		if before != 0 {
			w.focusTerminal()
		}
	})
}

// paneView makes the terminal of p, with its find bar.
func (w *window) paneView(p *pane) {
	t := p.tab
	// A press on a divider that does not move it leaves the focus there,
	// until the pointer comes back.
	ui.Box().Style(fill).OnHover(func(in bool) {
		if in && t.split() && !w.c.FocusTakesText() && !w.c.FocusInOverlay() {
			w.focusTerminal()
		}
	}).Children(func() {
		w.terminalView(p)
		ui.Show(p.find.open, func() { w.findBar(p) })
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
