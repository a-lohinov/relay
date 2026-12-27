package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// group is a titled group of tabs in the sidebar: a project, whose tabs
// start in its folder, or shells the user put together.
type group struct {
	id string
	// path is the folder of a project, "" for a group without one.
	path string
	name *ui.Signal[string]
	open *ui.Signal[bool]
	// color is the name of its color, "" for none (see groupColors).
	color *ui.Signal[string]
	// renaming shows a field in place of the name.
	renaming *ui.Signal[bool]
	// row is its title in the sidebar.
	row ui.Element
}

func (g *group) isProject() bool { return g.path != "" }

func (w *window) newGroup(name, path, color string) *group {
	w.next++
	return &group{
		id: fmt.Sprint("group-", w.next), path: path, color: ui.NewSignal(color),
		name: ui.NewSignal(name), open: ui.NewSignal(true), renaming: ui.NewSignal(false),
	}
}

// addGroup adds a group after the others.
func (w *window) addGroup(name, path string) *group {
	g := w.newGroup(name, path, "")
	w.groups.Set(append(slices.Clone(w.groups.Peek()), g))
	return g
}

// tabsIn returns the tabs of all in g, the pinned ones first.
func tabsIn(all []*tab, g *group) []*tab {
	var pinned, in []*tab
	for _, t := range all {
		switch {
		case t.group != g:
		case t.pinned.Get():
			pinned = append(pinned, t)
		default:
			in = append(in, t)
		}
	}
	return append(pinned, in...)
}

// ordered returns the tabs as the sidebar lists them.
func (w *window) ordered() []*tab {
	all := w.tabs.Peek()
	var out []*tab
	for _, g := range w.groups.Peek() {
		out = append(out, tabsIn(all, g)...)
	}
	return out
}

// moveTab moves t to the end of g. The shell stays in the folder it is in.
func (w *window) moveTab(t *tab, g *group) {
	if t.group != g {
		w.placeTab(t, g, nil)
	}
}

// beside returns the tab that t trades places with to move by n in its
// group, or nil at its ends. Pinned tabs stay above the others.
func (w *window) beside(t *tab, n int) *tab {
	in := tabsIn(w.tabs.Peek(), t.group)
	i := slices.Index(in, t) + n
	if i < 0 || i >= len(in) || in[i].pinned.Peek() != t.pinned.Peek() {
		return nil
	}
	return in[i]
}

// shiftTab moves t up or down in its group.
func (w *window) shiftTab(t *tab, n int) {
	other := w.beside(t, n)
	if other == nil {
		return
	}
	tabs := slices.Clone(w.tabs.Peek())
	i, j := slices.Index(tabs, t), slices.Index(tabs, other)
	tabs[i], tabs[j] = tabs[j], tabs[i]
	w.trade()
	w.tabs.Set(tabs)
}

// canShiftGroup is whether g can move by n in the sidebar.
func (w *window) canShiftGroup(g *group, n int) bool {
	i := slices.Index(w.groups.Peek(), g) + n
	return i >= 0 && i < len(w.groups.Peek())
}

// shiftGroup moves g up or down in the sidebar.
func (w *window) shiftGroup(g *group, n int) {
	if !w.canShiftGroup(g, n) {
		return
	}
	groups := slices.Clone(w.groups.Peek())
	i := slices.Index(groups, g)
	groups[i], groups[i+n] = groups[i+n], groups[i]
	w.orderGroups(groups)
}

// groupTab puts t in a group of its own, whose name the user can type.
func (w *window) groupTab(t *tab) {
	g := w.addGroup(w.randomName(), "")
	w.moveTab(t, g)
	w.setSidebar(true) // where the field is
	g.renaming.Set(true)
}

// The words of the names that groups get until the user names them.
var (
	nameFirst = strings.Fields("amber autumn bold brisk calm cedar clever copper coral crisp dusty early fading gentle golden hidden humming icy jade kind lively lunar mellow misty mossy noble patient quiet rapid rustic silent silver solar steady sunny swift velvet vivid wandering wild")
	nameLast  = strings.Fields("anchor aurora basin beacon breeze brook canyon cloud comet cove creek delta dune ember falcon fern field fjord forest glacier grove harbor heron island lagoon lantern maple meadow mesa orbit otter pebble pine prairie raven reef ridge river summit tundra valley willow")
)

// randomName returns a name no group of the window has, as "humming-tundra".
func (w *window) randomName() string {
	for {
		name := nameFirst[rand.IntN(len(nameFirst))] + "-" + nameLast[rand.IntN(len(nameLast))]
		if !slices.ContainsFunc(w.groups.Peek(), func(g *group) bool { return g.name.Peek() == name }) {
			return name
		}
	}
}

// dropEmptyGroups removes the groups without tabs. Projects stay.
func (w *window) dropEmptyGroups() {
	all := w.tabs.Peek()
	groups := w.groups.Peek()
	kept := slices.DeleteFunc(slices.Clone(groups), func(g *group) bool {
		return !g.isProject() && len(tabsIn(all, g)) == 0
	})
	if len(kept) != len(groups) {
		w.groups.Set(kept)
	}
}

// removeProject takes a project off the sidebar. Its tabs run on, in a
// group of its name in its place.
func (w *window) removeProject(g *group) {
	saveProjects(slices.DeleteFunc(loadProjects(), func(p project) bool { return p.Path == g.path }))
	groups := slices.Clone(w.groups.Peek())
	i := slices.Index(groups, g)
	if tabs := tabsIn(w.tabs.Peek(), g); len(tabs) > 0 {
		groups[i] = w.newGroup(g.name.Peek(), "", g.color.Peek())
		for _, t := range tabs {
			t.group = groups[i]
		}
	} else {
		groups = slices.Delete(groups, i, i+1)
	}
	w.groups.Set(groups)
	w.tabs.Set(slices.Clone(w.tabs.Peek()))
}

// closeTabsOf closes the tabs of g, once the user confirms it when
// commands run in them. A group goes with its last tab; a project stays.
func (w *window) closeTabsOf(g *group) {
	tabs := tabsIn(w.tabs.Peek(), g)
	busy := 0
	for _, t := range tabs {
		if len(t.busy()) > 0 {
			busy++
		}
	}
	closeAll := func() {
		for _, t := range tabs {
			w.closeTab(t.id)
		}
	}
	if busy == 0 || !current.ConfirmClose {
		closeAll()
		return
	}
	w.confirm("Close all tabs in “"+g.name.Peek()+"”?", stillRunning(busy, "Closing the tabs"), "Close Tabs", closeAll)
}

// rename names g, unless name is blank.
func (w *window) rename(g *group, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	g.name.Set(name)
	if g.isProject() {
		saved := loadProjects()
		for i := range saved {
			if saved[i].Path == g.path {
				saved[i].Name = name
			}
		}
		saveProjects(saved)
	}
}

// chooseProject has the user choose the folders of projects to add, and
// opens a tab in each.
func (w *window) chooseProject() {
	// The dialog blocks until it closes.
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: w.win, Directory: true, Multiple: true, CreateDirectories: true,
			ButtonLabel: "Add Project", Message: "Choose a folder. New tabs in the project open there.",
		})
		w.c.Post(func() {
			if err != nil {
				showError("Relay can’t add the project", err)
				return
			}
			for _, path := range paths {
				w.newTab(w.addProject(path))
			}
		})
	}()
}

// addProject returns the project of the folder at path, adding it if the
// window has none.
func (w *window) addProject(path string) *group {
	path = filepath.Clean(path)
	for _, g := range w.groups.Peek() {
		if g.path == path {
			return g
		}
	}
	name, color := filepath.Base(path), ""
	saved := loadProjects()
	if i := slices.IndexFunc(saved, func(p project) bool { return p.Path == path }); i >= 0 {
		name = saved[i].Name // another window added it
		color = saved[i].Color
	} else {
		saveProjects(append(saved, project{Path: path, Name: name}))
	}
	g := w.addGroup(name, path)
	g.color.Set(color)
	return g
}

// project is a project as the preferences keep it, for new windows and the
// next launch.
type project struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Color is that of its group.
	Color string `json:"color,omitempty"`
	// Used is when a tab opened in it last, in Unix seconds.
	Used int64 `json:"used,omitempty"`
}

const projectsKey = "projects"

func loadProjects() []project {
	var saved []project
	preferences.Get(projectsKey, &saved)
	return saved
}

func saveProjects(saved []project) { _ = preferences.Set(projectsKey, saved) }

// usedProject keeps that a tab opens in the project at path.
func usedProject(path string) {
	saved := loadProjects()
	for i := range saved {
		if saved[i].Path == path {
			saved[i].Used = time.Now().Unix()
			saveProjects(saved)
			return
		}
	}
}

// recentProjects are at most n of the window's projects, the one used last
// first. In an effect, it follows them.
func (w *window) recentProjects(n int) []*group {
	used := map[string]int64{}
	for _, p := range loadProjects() {
		used[p.Path] = p.Used
	}
	out := slices.DeleteFunc(slices.Clone(w.groups.Get()), func(g *group) bool { return !g.isProject() })
	slices.SortStableFunc(out, func(a, b *group) int { return cmp.Compare(used[b.path], used[a.path]) })
	return out[:min(n, len(out))]
}

// groupColors are the colors a group can have, to tell it by.
var groupColors = []struct {
	name  string
	color s.Color
}{
	{"Red", s.LightDark(s.Hex("#b8242a"), s.Hex("#ff6369"))},
	{"Orange", s.LightDark(s.Hex("#a84300"), s.Hex("#ff8b3e"))},
	{"Yellow", s.LightDark(s.Hex("#7d5700"), s.Hex("#ffc53d"))},
	{"Green", s.LightDark(s.Hex("#136c45"), s.Hex("#3dd68c"))},
	{"Blue", s.LightDark(s.Hex("#005bbd"), s.Hex("#3b9eff"))},
	{"Purple", s.LightDark(s.Hex("#793aaf"), s.Hex("#bf7af0"))},
}

// paint gives g a color, or none for "".
func (w *window) paint(g *group, color string) {
	g.color.Set(color)
	if !g.isProject() {
		return
	}
	saved := loadProjects()
	for i := range saved {
		if saved[i].Path == g.path {
			saved[i].Color = color
		}
	}
	saveProjects(saved)
}

// copyPath puts the path of a folder on the clipboard.
func copyPath(path string) { mygo.Clipboard.WriteText(path) }

// showInFinder shows the folder at path in Finder.
func showInFinder(path string) {
	go func() { _ = exec.Command("/usr/bin/open", "-R", path).Run() }()
}

func pinLabel(t *tab) string {
	if t.pinned.Peek() {
		return "Unpin Tab"
	}
	return "Pin Tab"
}

func muteLabel(t *tab) string {
	if t.muted.Peek() {
		return "Unmute Tab"
	}
	return "Mute Tab"
}

// pin keeps t above the other tabs of its group, or lets it go.
func (w *window) pin(t *tab) {
	w.trade()
	t.pinned.Set(!t.pinned.Peek())
	w.tabs.Set(slices.Clone(w.tabs.Peek()))
}

// toggleUnread marks t as unread, or as read when it is.
func toggleUnread(t *tab) { t.unread.Set(!t.unread.Peek()) }

func unreadLabel(t *tab) string {
	if t.unread.Peek() {
		return "Mark as Read"
	}
	return "Mark as Unread"
}

// startRenamingGroup shows a field in place of g's name in the sidebar.
func (w *window) startRenamingGroup(g *group) {
	w.setSidebar(true)
	g.renaming.Set(true)
}

// newMenu is the context menu of the sidebar and of its button that opens
// tabs. Like the others, it has what one does there often: the menu bar and
// the Command Palette have the rest.
func (w *window) newMenu(m *ui.Menu) {
	m.Item("New Tab").Shortcut(ui.Super, ui.KeyT).OnClick(func() { w.newTab(nil) })
	m.Item("New Session").Shortcut(ui.Super, ui.KeyN).OnClick(w.newSession)
	m.Separator()
	m.Item("New Tab from Template…").Shortcut(ui.Super|ui.Alt, ui.KeyN).OnClick(w.chooseTemplate)
	m.Item("Add Project…").Shortcut(ui.Super, ui.KeyO).OnClick(w.chooseProject)
}

// tabMenu is the context menu of a tab.
func (w *window) tabMenu(m *ui.Menu, t *tab) {
	m.Item("Rename Tab…").OnClick(func() { w.startRenaming(t) })
	if t.pinned.Peek() {
		m.Item(pinLabel(t)).OnClick(func() { w.pin(t) })
	}
	m.Item(muteLabel(t)).OnClick(func() { t.muted.Set(!t.muted.Peek()) })
	m.Item(unreadLabel(t)).Shortcut(ui.Super|ui.Alt, ui.KeyU).OnClick(func() { toggleUnread(t) })
	m.Separator()
	m.Item("Move Tab Up").Shortcut(ui.Ctrl|ui.Shift, ui.KeyUp).Disabled(w.beside(t, -1) == nil).OnClick(func() { w.shiftTab(t, -1) })
	m.Item("Move Tab Down").Shortcut(ui.Ctrl|ui.Shift, ui.KeyDown).Disabled(w.beside(t, 1) == nil).OnClick(func() { w.shiftTab(t, 1) })
	m.Submenu("Move to Session", func(m *ui.Menu) {
		m.Item("New Session").Disabled(!t.group.isProject() && len(tabsIn(w.tabs.Peek(), t.group)) == 1).OnClick(func() { w.groupTab(t) })
		for i, g := range slices.DeleteFunc(slices.Clone(w.groups.Peek()), func(g *group) bool { return g == t.group }) {
			if i == 0 {
				m.Separator()
			}
			m.Item(g.name.Peek()).OnClick(func() { w.moveTab(t, g) })
		}
	})
	m.Separator()
	m.Item("Close Tab").Shortcut(ui.Super|ui.Shift, ui.KeyW).OnClick(func() { w.requestClose(t.id) })
}

// groupMenu is the context menu of a group's title.
func (w *window) groupMenu(m *ui.Menu, g *group) {
	kind := "Session"
	if g.isProject() {
		kind = "Project"
	}
	m.Item("New Tab in " + kind).OnClick(func() { w.newTab(g) })
	if g.isProject() {
		if gitDir(g.path) != "" {
			m.Item("New Tab in Worktree…").OnClick(func() { w.chooseWorktreeOf(g) })
		}
		m.Item("Show in Finder").OnClick(func() { showInFinder(g.path) })
	}
	m.Separator()
	m.Item("Rename " + kind + "…").OnClick(func() { w.startRenamingGroup(g) })
	m.Submenu("Color", func(m *ui.Menu) {
		m.Item("None").Checked(g.color.Peek() == "").OnClick(func() { w.paint(g, "") })
		for _, c := range groupColors {
			m.Item(c.name).Checked(g.color.Peek() == c.name).OnClick(func() { w.paint(g, c.name) })
		}
	})
	m.Separator()
	m.Item("Move " + kind + " Up").Disabled(!w.canShiftGroup(g, -1)).OnClick(func() { w.shiftGroup(g, -1) })
	m.Item("Move " + kind + " Down").Disabled(!w.canShiftGroup(g, 1)).OnClick(func() { w.shiftGroup(g, 1) })
	m.Separator()
	if g.isProject() {
		m.Item("Close All Tabs").Disabled(len(tabsIn(w.tabs.Peek(), g)) == 0).OnClick(func() { w.closeTabsOf(g) })
		m.Item("Remove Project").OnClick(func() { w.removeProject(g) })
	} else {
		m.Item("Close Session").OnClick(func() { w.closeTabsOf(g) })
	}
}
