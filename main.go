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
	sidebarWidth = 240
	headerHeight = 48
	cardMargin   = 4
	// A window less wide has no room for the sidebar.
	foldWidth = 680
	// The two Icon Buttons beside the window's own.
	actionsGap   = 6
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
	// usage is the limits of the AI tools.
	usage *ui.Signal[[]usage]
	tip   usageTip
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
		// The window's buttons sit in the sidebar's header, as in the design.
		TrafficLightPosition: &mygo.Point{X: 12, Y: 17},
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
	w.tip.w = w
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
	w.sidebar.Set(show)
	_ = preferences.Set(sidebarHiddenKey, !show)
}

// foldSidebar hides the sidebar as the window gets too narrow for it and
// the terminal, and brings it back as there is room.
func (w *window) foldSidebar(narrow bool) {
	switch {
	case narrow && w.sidebar.Peek():
		w.folded = true
		w.sidebar.Set(false)
	case !narrow && w.folded:
		w.folded = false
		w.sidebar.Set(true)
	}
}

// look is the colors of the components, opaque as in the design or over
// the translucent material.
type look struct{ primary, secondary, tertiary, hover, active, outline, border s.Color }

// inactive is lk in a window without the user's input, which steps back
// as the system's own do.
func (lk look) inactive() look {
	lk.primary, lk.secondary, lk.active = lk.secondary, lk.tertiary, lk.hover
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
	w.c.SetTooltipStyle(tooltipStyle)

	// Over the material, where the window shows one, the view draws no
	// background of its own and its colors let the material show.
	vibrant := w.c.Vibrancy()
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

	bar, size := w.c.TitleBar(), w.c.Size()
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
	// Where the buttons beside the window's own go: the end of the
	// sidebar's header or, without the sidebar, after the window's.
	actionsX := func() float32 {
		if w.sidebar.Get() {
			return sidebarWidth - 12 - actionsWidth
		}
		return max(bar.Get().Left+8, 12)
	}
	ui.Row().Style(fill).Children(func() {
		ui.Show(w.sidebar, w.sidebarView)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(cardMargin)).Children(func() {
			// Main Content: the terminal on Background, in a card.
			ui.Column().Style(fill, s.Radius(12), s.BorderWidth(1), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
				return s.Of(s.Background(cardColor(w.prefs.Get(), vibrant.Get())), s.BorderColor(w.look().border))
			})).Children(func() {
				// Header: the tab's title, which makes room for the buttons
				// as the sidebar goes. The card's border is above it: a DIP
				// less over the title centers it with the buttons.
				ui.Row().DragWindow().Style(s.Width(s.Fill), s.Height(40), s.Padding(3, 16, 5, 16), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Box().Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
						if w.sidebar.Get() {
							return s.Of(s.Width(0), ui.Animate(slide))
						}
						return s.Of(s.Width(actionsX()+actionsWidth+12-cardMargin-16), ui.Animate(slide))
					}))
					ui.Show(func() bool { return w.selected.Get() != "" }, func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Dynamic(func() s.Attr { return s.TextColor(w.look().primary) })).Children(func() {
							ui.DynamicOn(w.selected.Get, func(id string) {
								if t := w.find(id); t != nil {
									drawIcon(t.icon, 16)
									w.label(t, shortPath)
									ui.Show(func() bool { return t.focus.Get().branch.Get() != "" }, func() { w.branchView(t) })
									ui.Box().Style(s.Grow(1))
									// Zoom, by the panes it hides.
									ui.Show(t.split, func() {
										w.changingButton(func() *ui.SVG {
											if t.zoomed.Get() {
												return unzoomIcon
											}
											return zoomIcon
										}, func() string { return zoomLabel(t.zoomed.Get()) }, "⇧⌘↩", t.zoomPane)
									})
								}
							})
						})
					})
				})
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
					ui.DynamicOn(w.selected.Get, func(id string) {
						t := w.find(id)
						if t == nil {
							w.emptyView()
							return
						}
						// The panes take the width they end with as the sidebar
						// starts to move, so that their shells see one change
						// of size rather than one a frame.
						ui.Column().Style(s.Height(s.Fill), s.NoShrink(true), s.Dynamic(func() s.Attr {
							width := size.Get().Width - 2*cardMargin - 2
							if w.sidebar.Get() {
								width -= sidebarWidth
							}
							return s.Width(width)
						})).Children(func() { w.panesView(t) })
					})
				})
				ui.Show(func() bool { return w.selected.Get() != "" && len(w.usage.Get()) > 0 }, w.usageView)
			})
		})
		// Over both, so that they glide from one place to the other.
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(8), s.Gap(actionsGap), s.Dynamic(func() s.Attr {
			return s.Of(s.X(actionsX()), ui.Animate(glide))
		})).Children(w.windowActions)
	})
	w.paletteView()
}

// branchView makes the Git branch of t, after its title.
func (w *window) branchView(t *tab) {
	ui.Row().Label(func() string { return "Git branch " + t.focus.Get().branch.Get() }).Style(s.Gap(4), s.Margin(0, 0, 0, 8), s.Align(s.Center), s.NoShrink(true), s.MaxWidth(240), s.Dynamic(func() s.Attr {
		return s.TextColor(w.look().tertiary)
	})).Children(func() {
		ui.Icon(branchIcon).Style(s.Width(14), s.Height(14), s.NoShrink(true))
		ui.Text(func() string { return t.focus.Get().branch.Get() }).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20))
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
