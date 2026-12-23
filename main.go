// Relay is a terminal for macOS in MyGo's native UI. Each window holds
// tabs listed in a sidebar, in projects and groups or on their own; each
// tab runs a shell with the terminal plugin, which emulates it with
// Ghostty's libghostty-vt and draws it on the GPU.
package main

import (
	"encoding/json"
	"log"
	"slices"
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
	// The header of a card has its buttons, 32 high, headerInset from the
	// card's edges. headerMiddle is how far down the window their middle is,
	// which that of the window's buttons and of those beside them is too.
	headerInset  = 6
	cardHeader   = headerInset + 32 + headerInset
	headerMiddle = cardMargin + 1 + cardHeader/2
	// What the sidebar holds is sidebarInset from its edges.
	sidebarInset = 12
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
	// usage is the limits of the AI tools.
	usage *ui.Signal[[]usage]
	hints hints
}

// windows are the open windows, for the menu's items, which act on the
// focused one.
var windows = map[*mygo.Window]*window{}

// newWindow opens a window with the user's projects and one tab.
func newWindow() *window { return openWindow(nil) }

// openWindow is newWindow, with the tabs of the last launch when restored
// has them.
func openWindow(restored *savedWindow) *window {
	word() // rasterized before the window draws, for the empty state
	hidden := false
	preferences.Get(sidebarHiddenKey, &hidden)
	// The first window comes back where it was; more open beside it.
	stateKey := ""
	if len(windows) == 0 {
		stateKey = "main"
	}
	w := &window{
		tabs:     ui.NewSignalFunc([]*tab(nil), nil),
		groups:   ui.NewSignalFunc([]*group(nil), nil),
		selected: ui.NewSignal(""),
		palette:  ui.NewSignal(false),
		usage:    ui.NewSignalFunc([]usage(nil), nil),
		sidebar:  ui.NewSignal(!hidden),

		sidebarWidth: ui.NewSignal(savedSidebarWidth()),
		resizing:     ui.NewSignal(false),
		dragging:     ui.NewSignal(false),
		sliding:      ui.NewSignal(false),

		prefs:    ui.NewSignal(current),
		contrast: ui.NewSignal(increaseContrast()),
		looks:    make(chan struct{}, 1),
		restored: restored,
	}
	w.win = mygo.NewWindow(mygo.WindowOptions{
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
		Vibrancy: material(current.Translucent),
		Content:  ui.View(w.view),
	})
	windows[w.win] = w
	w.win.OnClose(func(e *mygo.CloseEvent) {
		// A quit asked for all the windows already.
		n := w.busy()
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
	w.hints.w = w
	w.win.OnClosed(func() {
		close(done)
		w.closed = true
		session.close(w)
		delete(windows, w.win)
		if front == w {
			front = nil
			menuBar.update()
		}
		for _, t := range w.tabs.Peek() {
			for _, p := range t.panes() {
				p.term.Close()
			}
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
	for _, p := range closed.panes() {
		p.term.Close()
	}
	tabs = slices.Delete(tabs, i, i+1)
	if len(tabs) == 0 {
		w.selected.Set("")
	} else if w.selected.Peek() == id {
		w.selected.Set(tabs[max(i-1, 0)].id)
	}
	w.tabs.Set(slices.DeleteFunc(slices.Clone(w.tabs.Peek()), func(t *tab) bool { return t == closed }))
	w.dropEmptyGroups()
	if len(tabs) == 0 && current.CloseWithLastTab {
		w.win.Close()
	}
}

// sidebarHiddenKey is the preference of new windows' sidebar, as the user
// last left it.
const sidebarHiddenKey = "sidebarHidden"

// toggleSidebar hides or shows the sidebar, as the user asks.
func (w *window) toggleSidebar() {
	show := !w.sidebar.Peek()
	w.folded = false
	w.setSidebar(show)
	_ = preferences.Set(sidebarHiddenKey, !show)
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
type look struct{ primary, secondary, tertiary, hover, active, outline, border s.Color }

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
	opaqueLook = look{colorPrimary, colorSecondary, colorTertiary, colorHover, colorActive, colorOutline, colorBorder}
	glassLook  = look{colorPrimary, glassSecondary, glassTertiary, glassHover, glassActive, glassOutline, glassBorder}
)

// The sidebar's coming and going: slide moves the layout and glide what is
// painted over it, alike.
var (
	sidebarMotion = ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.CubicBezier(0.4, 0, 0.1, 1)}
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
	return s.Of(s.TextColor(lk.secondary), s.Hover(s.Background(lk.hover), s.TextColor(colorPrimary)))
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
					w.cardHeaderView(func() bool { return true }, func() {})
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(w.emptyView)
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
}

// actionsX is where the buttons beside the window's own go: the end of the
// sidebar's header or, without the sidebar, after the window's.
func (w *window) actionsX() float32 {
	if w.sidebar.Get() {
		return w.sidebarSize() - sidebarInset - actionsWidth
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
	return ui.Column().Style(fill, s.Radius(12), s.BorderWidth(1), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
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
		ui.Icon(branchIcon).Style(s.Width(14), s.Height(14), s.NoShrink(true))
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
	mygo.Use(updater.Plugin)
	mygo.App.WhenReady(func() {
		// The settings the user chose last: by default the system's
		// appearance and a translucent background.
		current = loadSettings()
		mygo.Theme.SetSource(mygo.ThemeSource(current.Appearance))
		menuBar = newMenuBar()
		mygo.App.SetMenu(menuBar.bar)
		startShortcuts()
		startTooltips()
		watchContrast()
		startServices()
		go programPath() // for the settings not to wait for it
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
	})
	// Quitting asks once for all the windows.
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		n := 0
		var asks *window
		for win, w := range windows {
			n += w.busy()
			if asks == nil || win.IsFocused() {
				asks = w
			}
		}
		if n == 0 || quitting || e.SessionEnding || !current.ConfirmClose {
			session.finish()
			return
		}
		e.PreventDefault()
		asks.confirm("Quit Relay?", stillRunning(n, "Quitting"), "Quit", func() {
			quitting = true
			mygo.App.Quit()
		})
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
