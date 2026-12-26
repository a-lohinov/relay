package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// commands are the menu bar's items that change with the window in front:
// its state names them, and those that can do nothing are dimmed.
type commands struct {
	bar *mygo.Menu

	closePane, closeTab, restartPane, clear                              *mygo.MenuItem
	newHomeTab, worktree, attention                                      *mygo.MenuItem
	beside                                                               [4]*mygo.MenuItem // by direction
	splitRight, splitDown, zoomPane, previousPane, nextPane              *mygo.MenuItem
	newTabInGroup, renameTab, renameGroup, closeGroup, up, down, palette *mygo.MenuItem
	addProject                                                           *mygo.MenuItem
	sidebar, focusSidebar                                                *mygo.MenuItem
	bigger, smaller, actualSize                                          *mygo.MenuItem
	previousTab, nextTab                                                 *mygo.MenuItem
	tabs                                                                 [9]*mygo.MenuItem
	find, findNext, findPrevious, copyOutput                             *mygo.MenuItem
}

// menuBar is the app's, nil until it runs.
var menuBar *commands

// front is the window of Relay with the user's input, or nil: the settings
// or another app may have it.
var front *window

// lastFront is the window of Relay that had it last.
var lastFront *window

// windowItem makes an item that runs fn with the focused window of Relay.
func windowItem(label, keys string, fn func(w *window)) *mygo.MenuItem {
	return &mygo.MenuItem{Label: label, Accelerator: keys, Click: func(_ *mygo.MenuItem, win *mygo.Window) { onFocused(win, fn) }}
}

// onTab has fn run with the tab shown, if there is one.
func onTab(fn func(w *window, t *tab)) func(w *window) {
	return func(w *window) {
		if t := w.find(w.selected.Peek()); t != nil {
			fn(w, t)
		}
	}
}

// onPane has fn run with the pane that has the focus.
func onPane(fn func(w *window, p *pane)) func(w *window) {
	return onTab(func(w *window, t *tab) { fn(w, t.focus.Peek()) })
}

// onGroup has fn run with the group of the tab shown.
func onGroup(fn func(w *window, g *group)) func(w *window) {
	return onTab(func(w *window, t *tab) { fn(w, t.group) })
}

// newMenuBar makes the menu bar, in the order of Apple's guidelines. Every
// button and context menu of the windows has its command here.
func newMenuBar() *commands {
	m := &commands{
		addProject:   windowItem("Add Project…", "CmdOrCtrl+O", (*window).chooseProject),
		find:         windowItem("Find…", "CmdOrCtrl+F", onPane((*window).startFind)),
		findNext:     windowItem("Find Next", "CmdOrCtrl+G", onPane(func(_ *window, p *pane) { p.findNext(false) })),
		findPrevious: windowItem("Find Previous", "CmdOrCtrl+Shift+G", onPane(func(_ *window, p *pane) { p.findNext(true) })),
		copyOutput:   windowItem("Copy Last Output", "CmdOrCtrl+Shift+A", onPane((*window).copyOutput)),
		splitRight:   windowItem("Split Right", "CmdOrCtrl+D", onPane(func(w *window, p *pane) { w.splitPane(p, false) })),
		splitDown:    windowItem("Split Down", "CmdOrCtrl+Shift+D", onPane(func(w *window, p *pane) { w.splitPane(p, true) })),
		zoomPane:     windowItem("Zoom Pane", "CmdOrCtrl+Shift+Enter", onTab(func(_ *window, t *tab) { t.zoomPane() })),
		previousPane: windowItem("Previous Pane", "CmdOrCtrl+[", onTab(func(w *window, t *tab) { w.stepPane(t, -1) })),
		nextPane:     windowItem("Next Pane", "CmdOrCtrl+]", onTab(func(w *window, t *tab) { w.stepPane(t, 1) })),
		closeTab:     windowItem("Close Session", "CmdOrCtrl+Shift+W", onTab(func(w *window, t *tab) { w.requestClose(t.id) })),
		// The pane, the tab with its last one, or the window with no tabs.
		closePane: windowItem("Close", "CmdOrCtrl+W", func(w *window) {
			if t := w.find(w.selected.Peek()); t != nil {
				w.requestClosePane(t.focus.Peek())
			} else {
				w.win.Close()
			}
		}),
		clear:         windowItem("Clear Screen", "CmdOrCtrl+K", onPane(func(_ *window, p *pane) { p.term.ClearScreen() })),
		newHomeTab:    windowItem("New Session in Home", "CmdOrCtrl+Shift+T", (*window).newHomeTab),
		worktree:      windowItem("New Session in Worktree…", "CmdOrCtrl+Alt+T", (*window).chooseWorktree),
		attention:     windowItem("Go to Session Needing You", "CmdOrCtrl+J", (*window).showNeedy),
		restartPane:   windowItem("Restart Pane", "CmdOrCtrl+Shift+R", onPane((*window).restartPane)),
		newTabInGroup: windowItem("New Session in Group", "", onGroup((*window).newTab)),
		renameTab:     windowItem("Rename Session", "CmdOrCtrl+R", onTab((*window).startRenaming)),
		up:            windowItem("Move Session Up", "Ctrl+Shift+Up", onTab(func(w *window, t *tab) { w.shiftTab(t, -1) })),
		down:          windowItem("Move Session Down", "Ctrl+Shift+Down", onTab(func(w *window, t *tab) { w.shiftTab(t, 1) })),
		palette:       windowItem("Command Palette…", "CmdOrCtrl+P", (*window).openPalette),
		renameGroup: windowItem("Rename Group", "", onGroup(func(w *window, g *group) {
			w.setSidebar(true) // where the field is
			g.renaming.Set(true)
		})),
		closeGroup:   windowItem("Close Sessions in Group", "", onGroup((*window).closeTabsOf)),
		sidebar:      windowItem("Hide Sidebar", "CmdOrCtrl+B", (*window).toggleSidebar),
		focusSidebar: windowItem("Focus Sidebar", "CmdOrCtrl+Shift+E", (*window).focusSidebar),
		actualSize:   windowItem("Default Text Size", "CmdOrCtrl+0", onPane(func(_ *window, p *pane) { p.zoomBy(0) })),
		bigger:       windowItem("Bigger", "CmdOrCtrl+Plus", onPane(func(_ *window, p *pane) { p.zoomBy(1) })),
		smaller:      windowItem("Smaller", "CmdOrCtrl+-", onPane(func(_ *window, p *pane) { p.zoomBy(-1) })),
		previousTab:  windowItem("Show Previous Session", "CmdOrCtrl+Shift+[", func(w *window) { w.step(-1) }),
		nextTab:      windowItem("Show Next Session", "CmdOrCtrl+Shift+]", func(w *window) { w.step(1) }),
	}
	for d, it := range []struct{ label, key string }{toLeft: {"Pane Left", "Left"}, toRight: {"Pane Right", "Right"}, above: {"Pane Above", "Up"}, below: {"Pane Below", "Down"}} {
		m.beside[d] = windowItem(it.label, "CmdOrCtrl+Alt+"+it.key, onTab(func(w *window, t *tab) { w.focusToward(t, direction(d)) }))
	}
	var tabs []*mygo.MenuItem
	for i := range m.tabs {
		m.tabs[i] = windowItem(fmt.Sprint("Session ", i+1), fmt.Sprint("CmdOrCtrl+", i+1), func(w *window) { w.showTab(i) })
		tabs = append(tabs, m.tabs[i])
	}
	m.bar = mygo.NewMenu([]*mygo.MenuItem{
		{Label: appName, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { showSettings() }},
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "Shell", Submenu: []*mygo.MenuItem{
			{Label: "New Session", Accelerator: "CmdOrCtrl+T", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if focused(win) == nil {
					newWindow()
					return
				}
				onFocused(win, func(w *window) { w.newTab(nil) })
			}},
			{Label: "New Window", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { newWindow() }},
			m.newHomeTab,
			m.newTabInGroup,
			m.worktree,
			m.addProject,
			mygo.Separator(),
			m.splitRight,
			m.splitDown,
			mygo.Separator(),
			m.renameTab,
			m.renameGroup,
			m.restartPane,
			mygo.Separator(),
			m.closePane,
			m.closeTab,
			m.closeGroup,
			{Label: "Close Window", Role: mygo.RoleClose, Accelerator: "CmdOrCtrl+Alt+Shift+W"},
		}},
		{Role: mygo.RoleEditMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			m.copyOutput,
			{Role: mygo.RolePaste},
			{Role: mygo.RoleDelete},
			{Role: mygo.RoleSelectAll},
			mygo.Separator(),
			{Label: "Find", Submenu: []*mygo.MenuItem{m.find, m.findNext, m.findPrevious}},
		}},
		{Label: "View", Submenu: []*mygo.MenuItem{
			m.palette,
			m.sidebar,
			m.focusSidebar,
			mygo.Separator(),
			m.actualSize,
			m.bigger,
			m.smaller,
			mygo.Separator(),
			m.clear,
			{Label: "Toggle Dark Mode", Accelerator: "CmdOrCtrl+Shift+L", Click: func(*mygo.MenuItem, *mygo.Window) { toggleDark() }},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindow, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleZoom},
			mygo.Separator(),
			m.zoomPane,
			m.previousPane,
			m.nextPane,
			m.beside[toLeft],
			m.beside[toRight],
			m.beside[above],
			m.beside[below],
			mygo.Separator(),
			m.previousTab,
			m.nextTab,
			m.attention,
			{Label: "Go to Session", Submenu: tabs},
			m.up,
			m.down,
			mygo.Separator(),
			{Role: mygo.RoleFront},
		}},
		{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{
			{Label: "Keyboard Shortcuts", Click: func(*mygo.MenuItem, *mygo.Window) { showSettingsPage("Shortcuts") }},
		}},
	})
	return m
}

// update has the items say what they do in the window in front.
func (m *commands) update() {
	if m == nil {
		return
	}
	enable := func(on bool, items ...*mygo.MenuItem) {
		for _, it := range items {
			if it.IsEnabled() != on {
				it.SetEnabled(on)
			}
		}
	}
	var t *tab
	n, sidebar := 0, true
	if front != nil {
		t, n, sidebar = front.find(front.selected.Peek()), len(front.tabs.Peek()), front.sidebar.Peek()
	}
	enable(front != nil, m.newHomeTab, m.addProject, m.closePane, m.sidebar, m.palette)
	enable(t != nil && t.focus.Peek().find.open.Peek(), m.findNext, m.findPrevious)
	enable(t != nil, m.focusSidebar, m.find, m.copyOutput, m.closeTab, m.splitRight, m.splitDown, m.newTabInGroup, m.worktree, m.restartPane, m.renameTab, m.renameGroup, m.closeGroup, m.clear, m.actualSize, m.bigger, m.smaller)
	enable(t != nil && front.beside(t, -1) != nil, m.up)
	enable(t != nil && front.beside(t, 1) != nil, m.down)
	enable(n > 1, m.previousTab, m.nextTab, m.attention)
	for i, it := range m.tabs {
		enable(i < n, it)
	}
	split := t != nil && len(t.panes()) > 1
	enable(split, m.zoomPane, m.previousPane, m.nextPane)
	enable(split, m.beside[:]...)
	label := func(it *mygo.MenuItem, label string) {
		if it.Label != label {
			it.SetLabel(label)
		}
	}
	label(m.sidebar, sidebarLabel(sidebar))
	label(m.zoomPane, zoomLabel(split && t.zoomed.Peek()))
	if split {
		label(m.closePane, "Close Pane")
	} else {
		label(m.closePane, "Close")
	}
}

// step shows the tab n after the one shown in the sidebar's order, around
// its ends.
func (w *window) step(n int) {
	tabs := w.ordered()
	for i, t := range tabs {
		if t.id == w.selected.Peek() {
			w.show(tabs[(i+n+len(tabs))%len(tabs)])
			return
		}
	}
}

// showNeedy shows the next tab that waits for the user: one that needs an
// answer before one that is only unread. It beeps when none does.
func (w *window) showNeedy() {
	tabs := w.ordered()
	i := slices.IndexFunc(tabs, func(t *tab) bool { return t.id == w.selected.Peek() })
	var needy *tab
	for n := 1; n <= len(tabs); n++ {
		t := tabs[(i+n)%len(tabs)]
		if t.id != w.selected.Peek() && t.mark() >= markUnread && (needy == nil || t.mark() > needy.mark()) {
			needy = t
		}
	}
	if needy == nil {
		mygo.Shell.Beep()
		return
	}
	for _, p := range needy.panes() {
		if p.state.Peek() == agentBlocked {
			needy.focus.Set(p)
			break
		}
	}
	w.show(needy)
}

// showTab shows the tab at i in the sidebar's order, if there is one.
func (w *window) showTab(i int) {
	tabs := w.ordered()
	if i >= 0 && i < len(tabs) {
		w.show(tabs[i])
	}
}

// show shows t, and its row in the sidebar.
func (w *window) show(t *tab) {
	t.group.open.Set(true)
	w.selected.Set(t.id)
}
