// Relay is a terminal for macOS in MyGo's native UI. Each window holds
// tabs listed in a sidebar, in projects and groups or on their own; each
// tab runs a shell with the terminal plugin, which emulates it with
// Ghostty's libghostty-vt and draws it on the GPU.
package main

import (
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

const (
	appName      = "Relay"
	footerHeight = 48
	// The cards are cardMargin from the window's edges and from each other.
	cardMargin = 6
	// The corners of what is in another box are those of the box less what is
	// between them, for the border to be as wide around a corner as along the
	// edges. All start from the window's, which macOS rounds.
	windowRadius = 16
	cardRadius   = windowRadius - cardMargin
	// The header of a card has its buttons, 32 high, headerInset from the
	// card's edges. headerMiddle is how far down the window their middle is,
	// which that of the window's buttons and of those beside them is too.
	headerInset  = 6
	cardHeader   = headerInset + 32 + headerInset
	headerMiddle = cardMargin + 1 + cardHeader/2
	// What the sidebar holds is sidebarInset from the window's edge and from
	// the card, which is cardMargin after the sidebar's own edge.
	sidebarInset = 12
	sidebarEnd   = sidebarInset - cardMargin
	// A window less wide has no room for the sidebar.
	foldWidth = 680
	// The two Icon Buttons beside the window's own. Without the sidebar all
	// that is in a row there is as far apart: iconGap from one icon to the
	// next, of which a button has 8 on each side.
	actionsGap   = 2
	iconGap      = 8 + actionsGap + 8
	actionsWidth = 2*32 + actionsGap
)

// window is a window of Relay: its tabs, their groups and the tab it shows.
type window struct {
	win      *mygo.Window
	c        *ui.Context
	tabs     *ui.Signal[[]*tab]
	groups   *ui.Signal[[]*group]
	selected *ui.Signal[string]
	sidebar  *ui.Signal[bool]
	// sidebarWidth is how wide the user has the sidebar. resizing is whether
	// its edge follows the pointer, and dragging whether the pointer holds it.
	sidebarWidth       *ui.Signal[float32]
	resizing, dragging *ui.Signal[bool]
	// sliding is whether the sidebar comes or goes, for the slides-th time.
	sliding *ui.Signal[bool]
	slides  int
	// trading is whether rows of the sidebar trade places, for the trades-th
	// time.
	trading *ui.Signal[bool]
	trades  int
	// slot is where what the pointer drags in the sidebar would go.
	slot *ui.Signal[slot]
	// held is that tab or group, nil for none.
	held *ui.Signal[any]
	// vibrant is whether the window shows the translucent material.
	vibrant ui.Reader[bool]
	// prefs is the settings, for the view to follow.
	prefs *ui.Signal[settings.Values]
	// contrast is whether the user asks macOS for more of it.
	contrast *ui.Signal[bool]
	// look returns the colors of the components, following the material.
	look func() look
	next int
	// looks has watchTools look what runs now.
	looks chan struct{}
	// restored is what the window brings back from the last launch, or nil.
	restored *savedWindow
	// closedOnes are the tabs and panes that the user can reopen, the last one
	// last. visited are the panes that they were at, of which at is the one now.
	closedOnes []closedThing
	visited    []*pane
	at         int
	// quick is whether it is the quick terminal (see quick.go).
	quick bool
	// closed is whether the window closed.
	closed bool
	// asking is whether a confirmation is open.
	asking bool
	// closing is whether the user confirmed that the window closes.
	closing bool
	// folded is whether the sidebar hid as the window got narrow, to come
	// back as it gets wide.
	folded bool
	// palette is whether the Command Palette is open.
	palette *ui.Signal[bool]
	// section is the only one of the palette's that it opens with, "" for all.
	section string
	// treesOf is the project whose worktrees it has, nil for the tab shown,
	// and repo its repository. making is the branch whose worktree is being
	// made, "" for none.
	treesOf *group
	repo    *ui.Signal[*repository]
	making  *ui.Signal[string]
	// drafting is whether the dialog that saves draft as a template is open.
	drafting *ui.Signal[bool]
	draft    *draft
	// overview is whether the list of agents is open, agents what it has, and
	// clock the time that it shows theirs at.
	overview *ui.Signal[bool]
	agents   *ui.Signal[[]agentRow]
	clock    *ui.Signal[time.Time]
	// usage is the limits of the AI tools.
	usage *ui.Signal[[]usage]
	// waits is how many of its tabs wait for the user.
	waits int
}

// windows are the open windows, for the menu's items, which act on the
// focused one.
var windows = map[*mygo.Window]*window{}

// newWindow opens a window with the user's projects and one tab.
func newWindow() *window { return openWindow(nil) }

// openWindow is newWindow, with the tabs of the last launch when restored
// has them.
func openWindow(restored *savedWindow) *window { return openWindowAs(restored, nil) }

// openWindowAs is openWindow, of the quick terminal at the place given when
// there is one.
func openWindowAs(restored *savedWindow, at *mygo.Rectangle) *window {
	hidden := false
	preferences.Get(sidebarHiddenKey, &hidden)
	// The first window comes back where it was; more open beside it.
	stateKey := ""
	if len(ordinary()) == 0 && at == nil {
		stateKey = "main"
	}
	w := &window{
		quick:    at != nil,
		tabs:     ui.NewSignalFunc([]*tab(nil), nil),
		groups:   ui.NewSignalFunc([]*group(nil), nil),
		selected: ui.NewSignal(""),
		palette:  ui.NewSignal(false),
		drafting: ui.NewSignal(false),
		repo:     ui.NewSignal[*repository](nil),
		making:   ui.NewSignal(""),
		overview: ui.NewSignal(false),
		agents:   ui.NewSignalFunc([]agentRow(nil), slices.Equal[[]agentRow]),
		clock:    ui.NewSignal(time.Time{}),
		usage:    ui.NewSignalFunc([]usage(nil), nil),
		sidebar:  ui.NewSignal(!hidden),

		sidebarWidth: ui.NewSignal(savedSidebarWidth()),
		resizing:     ui.NewSignal(false),
		dragging:     ui.NewSignal(false),
		sliding:      ui.NewSignal(false),

		prefs:    ui.NewSignal(current),
		contrast: ui.NewSignal(increaseContrast()), trading: ui.NewSignal(false), slot: ui.NewSignal(slot{}), held: ui.NewSignal[any](nil),
		looks:    make(chan struct{}, 1),
		restored: restored,
	}
	o := mygo.WindowOptions{
		Title:         appName,
		StateKey:      stateKey,
		Width:         1280,
		Height:        832,
		MinWidth:      560,
		MinHeight:     280,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		// The window's buttons sit in the sidebar's header, over the icons of
		// its rows, and as far into the card's corner without it.
		TrafficLightPosition: &mygo.Point{X: 20, Y: headerMiddle - 7},
		// The desktop shows, blurred, wherever the view draws no background,
		// unless the user turned it off in the settings.
		Vibrancy: material(current.InterfaceStyle),
		Content:  ui.View(w.view),
	}
	if at != nil {
		w.sidebar.Set(false)
		o.TitleBarStyle, o.TrafficLightPosition = mygo.TitleBarDefault, nil
		o.Panel, o.Frameless, o.CornerRadius = true, true, windowRadius
		o.Position, o.Width, o.Height = &mygo.Point{X: at.X, Y: at.Y}, at.Width, at.Height
	}
	w.win = mygo.NewWindow(o)
	windows[w.win] = w
	if at != nil {
		w.win.OnBlur(func() {
			if !w.asking && !w.closed {
				w.win.Hide()
			}
		})
	}
	w.win.OnClose(func(e *mygo.CloseEvent) {
		if w.isQuick() {
			if !e.Quitting && !w.closing {
				e.PreventDefault()
				w.win.Hide()
			}
			return
		}
		// A quit asked for all the windows already.
		n := w.busy()
		if keeps(current) && session.last(w) {
			n = w.ends(false) // Relay quits with it, and brings it back
		}
		if e.Quitting || w.closing || n == 0 || !current.ConfirmClose {
			return
		}
		e.PreventDefault()
		w.confirm("Close this window?", stillRunning(n, "Closing the window"), "Close Window", func() {
			w.closing = true
			w.win.Close()
		})
	})
	done := make(chan struct{})
	w.win.OnClosed(func() {
		close(done)
		w.closed = true
		stays := keeps(current) && !endAll && (session.quits() || w.isQuick() || session.last(w))
		session.close(w)
		delete(windows, w.win)
		updateBadge()
		updateTray(agentRows(allWindows(nil)), time.Now())
		if front == w {
			front = nil
			menuBar.update()
		}
		for _, t := range w.tabs.Peek() {
			for _, p := range t.panes() {
				if stays {
					p.leave()
				} else {
					p.end()
				}
			}
		}
		if !w.isQuick() && len(ordinary()) == 0 && !session.quits() {
			mygo.App.Quit() // the quick terminal is no window to stay for
		}
	})
	go w.watchUsage(done)
	go w.watchTools(done)
	return w
}

// find returns the tab of id, or nil.
func (w *window) find(id string) *tab {
	for _, t := range w.tabs.Peek() {
		if t.id == id {
			return t
		}
	}
	return nil
}

// showError tells the user what failed.
func showError(message string, err error) {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Message: message, Detail: err.Error()})
}

// closeTab closes the tab of id, choosing the one above it in the sidebar
// if it was shown. After the last one the window shows the empty state, or
// closes, as the settings have it.
func (w *window) closeTab(id string) {
	tabs := w.ordered()
	i := slices.IndexFunc(tabs, func(t *tab) bool { return t.id == id })
	if i < 0 {
		return
	}
	closed := tabs[i]
	w.rememberTab(closed)
	for _, p := range closed.panes() {
		p.end()
	}
	w.dropTab(closed)
	if len(tabs) == 1 && (current.CloseWithLastTab || w.isQuick()) {
		w.win.Close()
		return
	}
	var left []string
	for _, p := range closed.panes() {
		if dir := p.dir.Peek(); !slices.Contains(left, dir) {
			left = append(left, dir)
			w.leftFolder(dir)
		}
	}
}

// dropTab takes the tab closed out of the window, whatever becomes of its
// panes.
func (w *window) dropTab(closed *tab) {
	tabs, id := w.ordered(), closed.id
	i := slices.Index(tabs, closed)
	if i < 0 {
		return
	}
	w.forget(closed.panes()...)
	tabs = slices.Delete(tabs, i, i+1)
	if len(tabs) == 0 {
		w.selected.Set("")
	} else if w.selected.Peek() == id {
		w.selected.Set(tabs[max(i-1, 0)].id)
	}
	w.tabs.Set(slices.DeleteFunc(slices.Clone(w.tabs.Peek()), func(t *tab) bool { return t == closed }))
	w.dropEmptyGroups()
}

// sidebarHiddenKey is the preference of new windows' sidebar, as the user
// last left it.
const sidebarHiddenKey = "sidebarHidden"

// toggleSidebar hides or shows the sidebar, as the user asks.
func (w *window) toggleSidebar() {
	show := !w.sidebar.Peek()
	w.folded = false
	w.setSidebar(show)
	if !w.isQuick() {
		_ = preferences.Set(sidebarHiddenKey, !show)
	}
}

// foldSidebar hides the sidebar as the window gets too narrow for it and
// the terminal, and brings it back as there is room.
func (w *window) foldSidebar(narrow bool) {
	switch {
	case narrow && w.sidebar.Peek():
		w.folded = true
		w.setSidebar(false)
	case !narrow && w.folded:
		w.folded = false
		w.setSidebar(true)
	}
}

// look is the colors of the components, opaque as in the design or over
// the translucent material.
type look struct{ primary, secondary, tertiary, hover, active, chosen, outline, border s.Color }

// inactive is lk in a window without the user's input, which steps back
// as the system's own do.
func (lk look) inactive() look {
	lk.primary, lk.secondary = lk.secondary, lk.tertiary
	return lk
}

// contrasted is lk with the contrast that the user asks macOS for.
func (lk look) contrasted() look {
	lk.secondary, lk.tertiary = colorPrimary, lk.secondary
	lk.outline = lk.secondary
	lk.border = s.LightDark(s.RGBA(0, 0, 0, 0.5), s.RGBA(255, 255, 255, 0.5))
	return lk
}

var (
	opaqueLook = look{colorPrimary, colorSecondary, colorTertiary, colorHover, colorActive, colorChosen, colorOutline, colorBorder}
	glassLook  = look{colorPrimary, glassSecondary, glassTertiary, glassHover, glassActive, glassChosen, glassOutline, glassBorder}
)

// The sidebar's coming and going: slide moves the layout and glide what is
// painted over it, alike.
var (
	sidebarMotion = ui.Animation{Duration: 340 * time.Millisecond, Ease: ease}
	slide         = &ui.Transition{Animation: sidebarMotion, Size: true, Opacity: true, Pose: true}
	glide         = &ui.Transition{Animation: sidebarMotion, Pose: true}
)

// The styles of the design's components.
var (
	fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	// Icon Button: 32×32, round, Secondary; Hover and Primary under the
	// pointer.
	iconButton = s.Of(s.Width(32), s.Height(32), s.Radius(100), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	icon16     = s.Of(s.Width(16), s.Height(16))
)

// idle is the style of a button or an item not chosen, in lk.
func idle(lk look) s.Attr {
	return s.Of(s.TextColor(lk.secondary), s.Hover(s.Background(lk.hover), s.TextColor(colorPrimary)), ui.Animate(quick))
}

// view is the window's interface: the sidebar of tabs and the chosen tab's
// terminal in a card beside it.
func (w *window) view() {
	w.c = ui.Current()
	// Once, as the window opens: a Watch may write signals, a view may not.
	ui.Watch(func() bool { return true }, func(bool, bool) {
		if w.restored != nil {
			w.restore(*w.restored)
		}
		for _, p := range loadProjects() {
			w.addProject(p.Path)
		}
		if current.TabAtLaunch && len(w.tabs.Peek()) == 0 {
			w.newTab(nil)
		}
	})

	// Over the material, where the window shows one, the view draws no
	// background of its own and its colors let the material show.
	vibrant := w.c.Vibrancy()
	w.vibrant = vibrant
	active := w.c.WindowActive()
	w.look = func() look {
		lk := opaqueLook
		if vibrant.Get() {
			lk = glassLook
		}
		if !active.Get() {
			lk = lk.inactive()
		}
		if w.contrast.Get() {
			lk = lk.contrasted()
		}
		return lk
	}
	w.c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(colorCanvas)
	}))

	// The window's title, which the Window menu lists, is its tab's.
	setTitle := func(title string) {
		if w.win != nil { // none in tests
			w.win.SetTitle(title)
		}
	}
	ui.Effect(func() {
		if t := w.find(w.selected.Get()); t != nil {
			title := t.name()
			if dir := t.focus.Get().dir.Get(); dir != "" {
				title += " — " + shortPath(dir)
			}
			setTitle(title)
		} else {
			setTitle(appName)
		}
	})

	// The next launch brings the window back as it is.
	ui.Watch(func() string {
		if !w.prefs.Get().RestoreTabs {
			return "{}"
		}
		state, _ := json.Marshal(w.saved())
		return string(state)
	}, func(state, _ string) {
		if !w.closed {
			session.keep(w, state)
		}
	})

	size := w.c.Size()
	// Once the size is known: 0 is before the window's first.
	ui.Watch(func() bool { w := size.Get().Width; return w > 0 && w < foldWidth }, func(narrow, _ bool) { w.foldSidebar(narrow) })
	// What is seen is read.
	ui.Watch(func() string {
		if !active.Get() {
			return ""
		}
		return w.selected.Get()
	}, func(id, _ string) {
		if t := w.find(id); t != nil {
			t.unread.Set(false)
			w.refreshBranch(t.focus.Peek())
		}
	})
	ui.Watch(w.shows, func(p, _ *pane) {
		if p != nil {
			w.visit(p)
			menuBar.update()
		}
	})
	ui.Watch(w.waiting, func(n, _ int) {
		w.waits = n
		if w.win != nil && !w.closed {
			updateBadge()
		}
	})
	type shown struct {
		tools          string
		hidden, claude bool
	}
	ui.Watch(func() shown {
		v := w.prefs.Get()
		return shown{v.HiddenTools, v.HideTools, v.ClaudeLimits}
	}, func(_, _ shown) { w.refreshUsage() })
	// The menu bar follows the window in front.
	ui.Effect(func() {
		w.tabs.Get()
		w.sidebar.Get()
		if t := w.find(w.selected.Get()); t != nil {
			t.unread.Get()
			t.layout.Get()
			t.zoomed.Get()
			t.focus.Get().find.open.Get()
		}
		if active.Get() {
			front, lastFront = w, w
		} else if front == w {
			front = nil
		}
		menuBar.update()
	})
	ui.Row().Style(fill).Children(func() {
		ui.Show(w.sidebar, w.sidebarView)
		// Main Content: a card for each pane of the tab.
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(cardMargin)).Children(func() {
			ui.DynamicOn(w.selected.Get, func(id string) {
				if t := w.find(id); t != nil {
					w.panesView(t)
					return
				}
				w.card(func() {
					// The header lies over it, for the sky to fill the card.
					ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Overflow(s.Clip)).Children(w.emptyView)
					w.cardHeaderView(func() bool { return true }, func() {})
				})
			})
		})
		ui.Show(func() bool { return w.selected.Get() != "" && len(w.usage.Get()) > 0 }, w.usageView)
		ui.Show(func() bool { return w.sidebar.Get() || w.dragging.Get() }, w.sidebarHandle)
		// Over both, so that they glide from one place to the other.
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(headerMiddle-16), s.Gap(actionsGap), s.Dynamic(func() s.Attr {
			if w.resizing.Get() {
				return s.X(w.actionsX())
			}
			return s.Of(s.X(w.actionsX()), ui.Animate(glide))
		})).Children(w.windowActions)
	})
	w.paletteView()
	w.agentsView()
	w.draftView()
}

// actionsX is where the buttons beside the window's own go: the end of the
// sidebar's header or, without the sidebar, after the window's.
func (w *window) actionsX() float32 {
	if w.sidebar.Get() {
		return w.sidebarSize() - sidebarEnd - actionsWidth
	}
	return max(w.c.TitleBar().Get().Left+iconGap-8, 12)
}

// cardLead is the room that the header of the card at the window's corner
// leaves for the buttons there while the sidebar is hidden.
func (w *window) cardLead() float32 {
	const start = cardMargin + 1 + 16 // the card's border, and its header's padding
	return w.actionsX() + actionsWidth + iconGap - 8 - start
}

// card makes a card of the window, which holds content on the terminal's
// background.
func (w *window) card(content func()) ui.Element {
	return ui.Column().Style(fill, s.Radius(cardRadius), s.BorderWidth(1), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		return s.Of(s.Background(cardColor(w.prefs.Get(), w.vibrant.Get())), s.BorderColor(w.look().border))
	})).Children(content)
}

// cardHeaderView makes the header of a card, which drags the window. That of
// the card at the window's corner, as leading tells, makes room for the
// window's buttons as the sidebar goes. It is centered with them.
func (w *window) cardHeaderView(leading func() bool, content func()) {
	ui.Row().DragWindow().Style(s.Width(s.Fill), s.Height(cardHeader), s.Padding(headerInset, headerInset, headerInset, 16), s.Gap(0), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
			if w.sidebar.Get() || !leading() {
				return s.Of(s.Width(0), ui.Animate(slide))
			}
			return s.Of(s.Width(w.cardLead()), ui.Animate(slide))
		}))
		content()
	})
}

// branchView makes the Git branch of p, after its name. It takes the room
// it needs, and what is cut where there is none shows in its tooltip.
func (w *window) branchView(p *pane) {
	ui.Row().Label(func() string { return "Git branch " + p.branch.Get() }).Style(s.Gap(4), s.Margin(0, 0, 0, 8), s.Align(s.Center), s.MinWidth(0), s.Dynamic(func() s.Attr {
		return s.TextColor(w.look().tertiary)
	})).Children(func() {
		stillIcon(branchIcon)
		w.cutTooltip(ui.Text(p.branch).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20)), p.branch.Get)
	})
}

// focused returns the focused window of Relay, or nil.
func focused(win *mygo.Window) *window {
	if win == nil {
		return nil
	}
	return windows[win]
}

// onFocused runs fn with the focused window of Relay, if there is one.
func onFocused(win *mygo.Window, fn func(w *window)) {
	if w := focused(win); w != nil {
		win.Update(func() { fn(w) })
	}
}

// quitting is whether the user confirmed that Relay quits.
var quitting bool

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case serverFlag:
			signal.Ignore(syscall.SIGHUP, syscall.SIGINT)
			dir := os.Args[2]
			_ = os.Chdir("/") // it holds no disk
			if err := runServer(dir); err != nil {
				log.Fatal(err)
			}
			return
		case commandFlag:
			if len(os.Args) > 2 && os.Args[2] == "skill" {
				_, _ = os.Stdout.WriteString(skillFile())
				return
			}
			os.Exit(runCommand(os.Args[2:], os.Stdout, os.Stderr))
		}
	}
	mygo.Use(updater.Plugin)
	mygo.App.WhenReady(func() {
		// The settings the user chose last: by default the system's
		// appearance and a translucent background.
		current = loadSettings()
		mygo.Theme.SetSource(mygo.ThemeSource(current.Appearance))
		menuBar = newMenuBar()
		mygo.App.SetMenu(menuBar.bar)
		startShortcuts()
		watchContrast()
		startServices()
		startHotkeys()
		startControl()
		go findTools() // and the PATH, for the settings not to wait for it
		if keeps(current) {
			go func() { // for the first pane not to wait
				if conn, _, a, err := callServer(request{Do: "list"}, true); err == nil {
					conn.Close()
					serverPID.Store(int64(a.PID))
				}
			}()
			time.AfterFunc(3*time.Second, adoptShells) // once the windows have theirs
		}
		updater.SetAutomaticDownloads(updatesUnseen(current))
		updater.OnInstalled(func() { installed = true })
		go restartUnseen()
		var last []savedWindow
		if current.RestoreTabs {
			last = loadSession()
		}
		for i := range last {
			openWindow(&last[i])
		}
		if len(last) == 0 {
			newWindow()
		}
		if slices.Contains(os.Args[1:], unseenFlag) {
			mygo.App.Hide()
		}
	})
	// The links that the relay command opens too, and that open Relay.
	mygo.App.OnOpenURL(openLink)
	// Quitting asks once for all the windows.
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		n := 0
		var asks *window
		all := endAll || !keeps(current)
		for win, w := range windows {
			n += w.ends(all)
			if !w.isQuick() && (asks == nil || win.IsFocused()) {
				asks = w
			}
		}
		if n == 0 || asks == nil || quitting || e.SessionEnding || !current.ConfirmClose {
			session.finish()
			if all {
				stopServer()
			}
			return
		}
		e.PreventDefault()
		asks.confirm("Quit Relay?", stillRunning(n, "Quitting"), "Quit", func() {
			quitting, endAll = true, all
			mygo.App.Quit()
		})
		endAll = false // unless the user confirms it
	})
	// A click on the Dock icon with no windows open opens one.
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			newWindow()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
