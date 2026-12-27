package main

import (
	"fmt"
	"log"
	"path/filepath"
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
	id string
	// key is what nobody else can guess of it: its shell knows it, and the
	// server has the shell by it. opener is that of the pane whose program
	// opened it, "" for the user. opened is when it was.
	key, opener string
	opened      time.Time
	// link is to its shell, nil for one that Relay runs itself.
	link  *link
	owner *window
	tab   *tab
	term  *terminal.Terminal
	shell string
	// program is the title the running program set, "" for none.
	program *ui.Signal[string]
	// running is whether a command runs, as far as the shell tells: zsh does.
	running *ui.Signal[bool]
	// report is what the running program does, and reports whether it tells
	// so itself rather than by its title. changes counts those of its state.
	report  *ui.Signal[report]
	reports bool
	// tells is whether it tells so in a file, which goes before its title.
	tells   bool
	changes int
	// told is when the last notification of it came, and agentNote the one
	// that said what its state is, nil for none.
	told      time.Time
	agentNote *mygo.Notification
	// tool is the name of the program running in it, of those that Relay
	// knows, "" for none. tty is the device of its terminal, 0 until known,
	// which finds it. found is the program found last, since foundAt.
	tool    *ui.Signal[string]
	tty     int32
	found   string
	foundAt time.Time
	// pid is the process of tool, and talk its conversation, to go on with
	// at the next launch. turn counts the turns of a Codex.
	pid  int32
	talk *ui.Signal[talk]
	turn int
	// since is when report's state began, and worked when the work did that it
	// belongs to: waiting for an answer is a part of it. Both are zero before
	// the first.
	since, worked time.Time
	// started is when its command began, zero at a prompt, and command what
	// that is, the last one's after it. interactive is whether it took the
	// terminal over. elapsed is how long it runs, as the header tells it, and
	// result how the last one ended.
	started     time.Time
	command     []string
	interactive bool
	elapsed     *ui.Signal[time.Duration]
	result      *ui.Signal[result]
	// pending is a command to run once the shell is ready, "" for none.
	pending string
	// exit is the code that the last command ended with, if the shell told, and
	// sent when one was typed for an agent whose start is still to be told.
	// waiters are who waits for the pane to do something else.
	exit    int
	hasExit bool
	sent    time.Time
	waiters []chan struct{}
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
	if p.shellStatus().Phase != terminal.ShellIdle {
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

// start is what a pane begins with.
type start struct {
	dir string
	// shell is the ID of one that the server keeps, for the pane to show, "" for
	// a new one.
	shell string
	// opener is the key of the pane whose program opens this one, "" for the
	// user.
	opener string
	// zsh is whether it needs one, which tells how commands end.
	zsh bool
	// alone is whether its shell is not to be the server's.
	alone bool
}

// newPane starts a shell in dir for a pane of t, or tells the user why it
// can't and returns nil.
func (w *window) newPane(t *tab, dir string) *pane { return w.startPane(t, start{dir: dir}) }

// startPane is newPane, of what st says. With the ID of a shell that is no
// more, it returns nil.
func (w *window) startPane(t *tab, st start) *pane {
	w.next++
	p := &pane{
		id: fmt.Sprint(w.next), key: newKey(), opener: st.opener, opened: time.Now(), owner: w, tab: t,
		program: ui.NewSignal(""), running: ui.NewSignal(false), report: ui.NewSignal(idleReport), tool: ui.NewSignal(""), talk: ui.NewSignal(talk{}),
		elapsed: ui.NewSignal(time.Duration(0)), result: ui.NewSignal(result{}),
		dir: ui.NewSignal(st.dir), branch: ui.NewSignal(""), find: newFind(),
	}
	o := terminalOptions(current)
	if len(o.Command) == 0 {
		o.Command = []string{loginShell()}
	}
	if st.zsh && shellName(o.Command[0]) != "zsh" {
		o.Command = []string{"/bin/zsh"}
	}
	p.shell = shellName(o.Command[0])
	o.Dir, o.Env = st.dir, paneEnvironment(p.key)
	// The menu's commands, for the keys it does not get: ⌘= is ⌘+ too, and
	// Control-Tab goes through the tabs as in browsers.
	o.OnKey = func(mods ui.Modifiers, key ui.Key) bool {
		switch {
		case key == ui.KeyEqual && mods&^ui.Shift == ui.Super:
			p.zoomBy(1)
		case (key == ui.KeyUp || key == ui.KeyDown) && mods == ui.Super && !p.term.Viewport().Alt:
			w.jump(p, key == ui.KeyDown) // as in Terminal; the menu's have Shift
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
	o.OnSearch = func(st terminal.SearchStatus) { w.c.Post(func() { p.find.status.Set(st) }) }
	if st.shell != "" || keeps(current) && !st.alone {
		q := request{Do: "open", ID: p.key, Opener: st.opener, Dir: st.dir, Env: o.Env, Scrollback: o.Scrollback}
		q.Path, q.Args = shellCommand(o.Command)
		if st.shell != "" {
			q = request{Do: "attach", ID: st.shell}
		}
		l, err := connect(q)
		switch {
		case err == nil:
			if !w.link(p, l, o) {
				return nil
			}
			return p
		case st.shell != "":
			return nil
		}
		log.Print("the shells' server: ", err) // Relay runs the shell itself
	}
	// The callbacks run on a goroutine of the terminal.
	o.OnTitle = func(title string) { w.c.Post(func() { w.titled(p, title) }) }
	o.OnProgramStatus = func(all []terminal.ProgramStatus) { w.c.Post(func() { w.programs(p, all) }) }
	o.OnShellStatus = func(st terminal.ShellStatus) {
		at := time.Now()
		w.looksAt(st)
		w.c.Post(func() { w.shellSays(p, st, at) })
	}
	o.OnDirChange = func(dir string) { w.c.Post(func() { w.movedTo(p, dir) }) }
	o.OnBell = func() { w.c.Post(func() { w.bell(p.tab) }) }
	o.OnNotify = func(title, body string) { w.c.Post(func() { w.notify(p, title, body) }) }
	o.OnExit = func(int) { w.c.Post(func() { w.closePane(p) }) }
	if current.Shell == "" {
		o.Command = nil // as terminals start the user's own
		if st.zsh && p.shell == "zsh" && shellName(loginShell()) != "zsh" {
			o.Command = []string{"/bin/zsh", "-l"}
		}
	}
	term, err := terminal.New(o)
	if err != nil {
		showError("Relay can’t start "+p.shell, err)
		return nil
	}
	p.term = term
	w.refreshBranch(p)
	return p
}

// shellCommand is the path of the shell that command starts and what it goes
// by: a dash before its name, alone, makes it a login shell.
func shellCommand(command []string) (path string, args []string) {
	if len(command) == 1 {
		return command[0], []string{"-" + filepath.Base(command[0])}
	}
	return command[0], command
}

// link has p show the shell that l is connected to, in a terminal of o.
func (w *window) link(p *pane, l *link, o terminal.Options) bool {
	p.link, p.key, p.opener, p.tty = l, l.id, l.first.Opener, l.first.TTY
	l.on = func(e event) {
		switch e.Kind {
		case "title":
			w.c.Post(func() { w.titled(p, e.Text) })
		case "dir":
			w.c.Post(func() { w.movedTo(p, e.Text) })
		case "bell":
			w.c.Post(func() { w.bell(p.tab) })
		case "notify":
			w.c.Post(func() { w.notify(p, e.Text, e.Body) })
		case "programs":
			w.c.Post(func() { w.programs(p, e.Programs) })
		case "status":
			w.looksAt(e.Status)
			w.c.Post(func() { w.shellSays(p, e.Status, e.At) })
		case "exit":
			w.c.Post(func() { w.closePane(p) })
		}
	}
	o.Conn, o.ResizeByConn, o.ShellIntegration, o.NoExitMessage = l, true, false, true
	o.Command, o.Dir, o.Env = nil, "", nil
	o.OnClear = func(terminal.Clear) bool { l.clear(); return true }
	o.OnExit = func(int) {
		if l.isLost() {
			w.c.Post(func() { w.lostShell(p) })
		}
	}
	term, err := terminal.New(o)
	if err != nil {
		l.Close()
		showError("Relay can’t start "+p.shell, err)
		return false
	}
	p.term, l.term = term, term
	// What it is at since before the pane showed it.
	st := l.first
	if st.Dir != "" {
		p.dir.Set(st.Dir)
	}
	p.title = st.Title
	p.phase(st.Status.Phase)
	if !st.Started.IsZero() {
		p.began(st.Started)
		p.program.Set(st.Title)
	}
	if len(st.Programs) > 0 {
		p.reports = true
		p.report.Set(reported(st.Programs))
		p.since, p.worked = time.Now(), time.Now()
	}
	if st.Took > 0 && st.Status.Phase == terminal.ShellIdle {
		p.result.Set(resultOf(st.Status, st.Took))
		p.exit, p.hasExit = st.Status.ExitCode, st.Status.HasExitCode
		if st.Missed && st.Took >= notifyAfter {
			p.tab.unread.Set(true)
		}
	}
	close(l.ready)
	w.refreshBranch(p)
	w.lookIn(0)
	return true
}

// lostShell gives p, whose shell went with the server, a new one.
func (w *window) lostShell(p *pane) {
	t := p.tab
	if w.closed || w.find(t.id) == nil || !slices.Contains(t.panes(), p) {
		return
	}
	// One that ends as it starts is not to start again and again.
	w.replacePane(p, start{dir: p.dir.Peek(), opener: p.opener, alone: time.Since(p.opened) < 10*time.Second})
}

// shellStatus is what the shell of p says that it does.
func (p *pane) shellStatus() terminal.ShellStatus {
	if p.link != nil {
		return p.link.shellStatus()
	}
	return p.term.ShellStatus()
}

// clear clears p's screen, but for the line of its prompt.
func (p *pane) clear() {
	if p.link != nil {
		p.link.clear()
		return
	}
	p.term.ClearScreen()
}

// end ends the shell of p and what runs in it.
func (p *pane) end() {
	if p.link == nil {
		p.term.Close()
		return
	}
	go func() { // it may have to wait for what the user pasted
		p.link.end()
		p.term.Close()
	}()
}

// leave closes p, whose shell runs on if the server keeps it.
func (p *pane) leave() { p.term.Close() }

// titled takes a title that the terminal of p got.
func (w *window) titled(p *pane, title string) {
	p.titled(title)
	if p.tells && !p.reports {
		if titleState(title) != p.report.Peek().state {
			w.lookIn(50 * time.Millisecond) // the file is about to change
		}
	} else if !p.reports && !strings.HasPrefix(title, ttyTitle) {
		w.setReport(p, report{state: titleState(title), progress: unknown})
	}
}

// programs takes what the programs in p say that they do.
func (w *window) programs(p *pane, all []terminal.ProgramStatus) {
	p.reports = len(all) > 0
	w.setReport(p, reported(all))
}

// movedTo takes the folder that the shell of p went to.
func (w *window) movedTo(p *pane, dir string) {
	p.dir.Set(dir)
	w.refreshBranch(p)
}

// looksAt has what runs show at once, not as watchTools looks next: programs
// take a moment to start, and those over at once don't show.
func (w *window) looksAt(st terminal.ShellStatus) {
	if st.Phase == terminal.ShellRunning {
		w.lookIn(40*time.Millisecond, 120*time.Millisecond, 300*time.Millisecond, briefly+100*time.Millisecond)
	} else {
		w.lookIn(0)
	}
}

// shellSays takes what the shell of p does since at.
func (w *window) shellSays(p *pane, st terminal.ShellStatus, at time.Time) {
	p.phase(st.Phase)
	if st.Phase == terminal.ShellRunning {
		p.began(at)
	}
	if st.Phase == terminal.ShellIdle { // the command may have changed them
		w.ended(p, st, at)
		p.exit, p.hasExit = st.ExitCode, st.HasExitCode
		// Its prompt comes first, or the command would show twice.
		time.AfterFunc(100*time.Millisecond, func() { w.c.Post(p.runPending) })
		p.reports, p.tells = false, false
		w.setReport(p, idleReport)
		w.refreshBranch(p)
		w.refreshUsage()
	}
	p.said(st.Phase)
}

// splitPane opens a pane beside p, or below it when vertical, with a shell
// in the same folder. The two share p's room.
func (w *window) splitPane(p *pane, vertical bool) {
	if b := p.view.Bounds(); !vertical && b.W < 2*paneMinWidth+paneGap || vertical && b.H+cardHeader < 2*paneMinHeight+paneGap {
		mygo.Shell.Beep() // no room for two
		return
	}
	added := w.newPane(p.tab, w.folderOf(p))
	if added == nil {
		return
	}
	// Before its view is made, which takes the focus for it.
	p.tab.focus.Set(added)
	w.putBeside(p, added, vertical)
}

// folderOf is where a shell beside p starts: in its folder, unless that is on
// another computer, or gone.
func (w *window) folderOf(p *pane) string {
	if dir := p.dir.Peek(); isFolder(dir) {
		return dir
	}
	return w.newTabFolder()
}

// putBeside puts added into p's tab, in the half of p's room that is to the
// right, or below when vertical.
func (w *window) putBeside(p, added *pane, vertical bool) {
	t := p.tab
	added.tab = t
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
	if !slices.Contains(panes, p) || w.find(t.id) == nil {
		return
	}
	if len(panes) == 1 {
		w.closeTab(t.id)
		return
	}
	w.rememberPane(p)
	w.takeOut(p)
	p.end()
	w.leftFolder(p.dir.Peek())
}

// takeOut takes p out of its tab, which has others: the one beside it takes
// its room, and the focus if it had it.
func (w *window) takeOut(p *pane) {
	t := p.tab
	panes := t.panes()
	w.forget(p)
	if t.focus.Peek() == p {
		i := slices.Index(panes, p)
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
		w.replacePane(p, start{dir: w.folderOf(p), opener: p.opener})
	}
	if !current.ConfirmClose || !p.running.Peek() {
		restart()
		return
	}
	w.confirm("Restart this pane?", fmt.Sprintf("“%s” is still running. Restarting the pane ends it.", p.name()), "Restart Pane", restart)
}

// replacePane has a new pane of st in the place of p.
func (w *window) replacePane(p *pane, st start) {
	t := p.tab
	added := w.startPane(t, st)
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
	p.end()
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
	m.Item("Split Right").Shortcut(ui.Super, ui.KeyD).OnClick(func() { w.splitPane(p, false) })
	m.Item("Split Down").Shortcut(ui.Super|ui.Shift, ui.KeyD).OnClick(func() { w.splitPane(p, true) })
	if t := p.tab; len(t.panes()) > 1 {
		m.Item(zoomLabel(t.zoomed.Peek())).Shortcut(ui.Super|ui.Shift, ui.KeyEnter).OnClick(func() {
			w.focusPane(p)
			t.zoomPane()
		})
		m.Item("Equalize Pane Sizes").Shortcut(ui.Ctrl|ui.Super, ui.KeyEqual).OnClick(t.equalizePanes)
		w.moveMenu(m, p)
		m.Separator()
		m.Item("Close Pane").Shortcut(ui.Super, ui.KeyW).OnClick(func() { w.requestClosePane(p) })
	} else {
		w.moveMenu(m, p)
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
		w.progressView(p)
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

// progressView makes the bar under p's header while its program tells how far
// it is. It lies over the header's edge: the terminal keeps its size.
func (w *window) progressView(p *pane) {
	const height = 2*barPitch + barDot
	ui.Show(func() bool { r := p.report.Get(); return r.state == agentWorking && r.progress != unknown }, func() {
		percent := 0
		bar := ui.Box().Style(
			s.Position(s.Absolute), s.Left(16), s.Right(16), s.Top(cardHeader-height), s.Height(height), ui.Animate(quick), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
		).Draw(func(pt *ui.Painter, r ui.Rect) {
			drawBar(pt, r, float32(percent)/100, true, colorDone, w.look().outline)
		})
		ui.Effect(func() {
			percent = max(p.report.Get().progress, 0)
			bar.Repaint()
		})
	})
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
		left := room() - 2 - 16 - headerInset - programWidth - 7 // with its icon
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
		title := ui.Row().Style(s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Dynamic(func() s.Attr {
			if focused() {
				return s.TextColor(w.look().primary)
			}
			return s.TextColor(w.look().tertiary)
		})).Children(func() {
			drawProgram(p.icon, func() mood { return p.moodOf(false) })
			w.cutTooltip(w.label(name, p.dir.Get, shortPath), func() string {
				if dir := p.dir.Get(); dir != "" && w.prefs.Get().ShowFolder {
					return name() + "\n" + shortPath(dir)
				}
				return name()
			})
			ui.Show(func() bool { return p.branch.Get() != "" }, func() { w.branchView(p) })
			w.openedView(p)
			ui.Show(func() bool {
				return room() >= statusRoom && (p.elapsed.Get() > 0 || p.result.Get().outcome != outcomeNone)
			}, func() { w.statusView(p) })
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
