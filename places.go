package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// closedThing is a tab, or a pane of one, that was closed and can come back:
// its shell anew in the same folder, and its agent with their conversation.
type closedThing struct {
	// tab is what it was with its panes, or with the one pane alone.
	tab savedTab
	// group is what the tab was in, and before the tab after it there, nil for
	// none.
	group  *group
	before *tab
	// of is the tab that the pane was in, nil for a whole tab. beside are the
	// panes that it shared its room with, as first or second and in the
	// direction and the part that layout has.
	of            *tab
	beside        []*pane
	first         bool
	vertical      bool
	percent       float32
	name, project string
}

// closedMost is how many closed things a window remembers.
const closedMost = 20

func (w *window) remember(c closedThing) {
	w.closedOnes = append(w.closedOnes, c)
	if n := len(w.closedOnes); n > closedMost {
		w.closedOnes = slices.Clone(w.closedOnes[n-closedMost:])
	}
	menuBar.update()
}

// rememberTab keeps t, about to close, for the user to reopen.
func (w *window) rememberTab(t *tab) {
	l := t.layout.Peek()
	in := tabsIn(w.tabs.Peek(), t.group)
	c := closedThing{
		group: t.group, name: t.group.name.Peek(), project: t.group.path,
		tab: savedTab{
			Name: t.custom.Peek(), Pinned: t.pinned.Peek(), Muted: t.muted.Peek(),
			Focus: max(slices.Index(l.panes(), t.focus.Peek()), 0), Panes: *l.saved(),
		},
	}
	if i := slices.Index(in, t); i >= 0 && i+1 < len(in) {
		c.before = in[i+1]
	}
	w.remember(c)
}

// rememberPane keeps p, about to close beside others.
func (w *window) rememberPane(p *pane) {
	c := closedThing{of: p.tab, tab: savedTab{Panes: *(&layout{pane: p}).saved()}}
	if parent := p.tab.layout.Peek().parentOf(p); parent != nil {
		other := parent.second
		c.vertical, c.percent, c.first = parent.vertical, parent.percent.Peek(), parent.first.pane == p
		if !c.first {
			other = parent.first
		}
		c.beside = other.panes()
	}
	w.remember(c)
}

// parentOf is the layout that has p as one of its two, nil for none.
func (l *layout) parentOf(p *pane) *layout {
	if l.pane != nil {
		return nil
	}
	if l.first.pane == p || l.second.pane == p {
		return l
	}
	if in := l.first.parentOf(p); in != nil {
		return in
	}
	return l.second.parentOf(p)
}

// around is the least part of l that has all of panes.
func (l *layout) around(panes []*pane) *layout {
	if l.pane == nil {
		for _, in := range []*layout{l.first, l.second} {
			all := in.panes()
			if !slices.ContainsFunc(panes, func(p *pane) bool { return !slices.Contains(all, p) }) {
				return in.around(panes)
			}
		}
	}
	return l
}

// swap is l with to in the place of its part old.
func (l *layout) swap(old, to *layout) *layout {
	if l == old {
		return to
	}
	if l.pane != nil {
		return l
	}
	first, second := l.first.swap(old, to), l.second.swap(old, to)
	if first == l.first && second == l.second {
		return l
	}
	return &layout{vertical: l.vertical, first: first, second: second, percent: l.percent}
}

// folders are those of s.
func (s *savedLayout) folders() []string {
	if s.First == nil || s.Second == nil {
		return []string{s.Dir}
	}
	return append(s.First.folders(), s.Second.folders()...)
}

// afresh is s for shells to start anew, whose own ended, with the agents that
// ran in them.
func (s *savedLayout) afresh() *savedLayout {
	out := *s
	out.Shell = ""
	if s.First != nil && s.Second != nil {
		out.First, out.Second = s.First.afresh(), s.Second.afresh()
	} else if last := (talk{s.Agent, s.Conversation}).command(); last != "" {
		out.Command = last
	}
	return &out
}

// canReopen is whether the window has something closed to bring back.
func (w *window) canReopen() bool { return len(w.closedOnes) > 0 }

// reopen brings back the tab or the pane closed last. Those whose folders are
// gone, as with a worktree, are not to be.
func (w *window) reopen() {
	for len(w.closedOnes) > 0 {
		c := w.closedOnes[len(w.closedOnes)-1]
		w.closedOnes = w.closedOnes[:len(w.closedOnes)-1]
		if slices.ContainsFunc(c.tab.Panes.folders(), isFolder) {
			w.bringBack(c)
			menuBar.update()
			return
		}
	}
	menuBar.update()
	mygo.Shell.Beep()
}

func (w *window) bringBack(c closedThing) {
	saved := c.tab.Panes.afresh()
	if c.of != nil && w.find(c.of.id) == c.of {
		t := c.of
		l := w.restoreLayout(t, saved)
		if l == nil {
			return
		}
		all := t.layout.Peek()
		panes := all.panes()
		left := slices.DeleteFunc(slices.Clone(c.beside), func(p *pane) bool { return !slices.Contains(panes, p) })
		other := all
		if len(left) > 0 {
			other = all.around(left)
		}
		percent := c.percent
		if percent <= 0 || percent >= 100 {
			percent = 50
		}
		both := &layout{vertical: c.vertical, first: other, second: l, percent: ui.NewSignal(percent)}
		if c.first {
			both.first, both.second = l, other
		}
		t.focus.Set(l.pane)
		t.zoomed.Set(false)
		t.layout.Set(all.swap(other, both))
		w.show(t)
		return
	}
	g := c.group
	if c.of != nil {
		g = w.shownGroup() // its tab closed since
	} else if !slices.Contains(w.groups.Peek(), g) {
		if g = nil; c.project != "" {
			g = w.addProject(c.project)
		} else if i := slices.IndexFunc(w.groups.Peek(), func(o *group) bool { return !o.isProject() && o.name.Peek() == c.name }); i >= 0 {
			g = w.groups.Peek()[i] // with another of its tabs, reopened before
		} else {
			g = w.addGroup(c.name, "")
			g.color.Set(c.group.color.Peek())
		}
	}
	t := w.blankTab(g)
	l := w.restoreLayout(t, saved)
	if l == nil {
		w.dropEmptyGroups()
		return
	}
	t.custom.Set(c.tab.Name)
	t.pinned.Set(c.tab.Pinned)
	t.muted.Set(c.tab.Muted)
	w.addTab(t, l)
	panes := l.panes()
	t.focus.Set(panes[min(c.tab.Focus, len(panes)-1)])
	if c.before != nil && w.find(c.before.id) == c.before && c.before.group == t.group {
		w.placeTab(t, t.group, c.before)
	}
}

// visit takes that the user is at p now, for goBack to come back to it.
func (w *window) visit(p *pane) {
	if w.at < len(w.visited) && w.visited[w.at] == p {
		return
	}
	// Going on from an earlier one forgets those after it, as in browsers.
	w.visited = append(w.visited[:min(w.at+1, len(w.visited))], p)
	if n := len(w.visited); n > 100 {
		w.visited = slices.Clone(w.visited[n-100:])
	}
	w.at = len(w.visited) - 1
}

// forget takes the panes that go from their places out of those visited, before
// the user is shown another in place of theirs: they did not go there.
func (w *window) forget(panes ...*pane) {
	var left []*pane
	at := w.at
	for i, p := range w.visited {
		if !slices.Contains(panes, p) {
			left = append(left, p)
		} else if i <= w.at {
			at--
		}
	}
	w.visited, w.at = left, max(at, 0)
}

// shows is the pane that the window shows with the focus, nil for none.
func (w *window) shows() *pane {
	if t := w.find(w.selected.Get()); t != nil {
		return t.focus.Get()
	}
	return nil
}

// placeBeside is the index in visited of the pane n away that is still open and
// not the one shown, -1 for none.
func (w *window) placeBeside(n int) int {
	var here *pane
	if t := w.find(w.selected.Peek()); t != nil {
		here = t.focus.Peek()
	}
	for i := w.at + n; i >= 0 && i < len(w.visited); i += n {
		if p := w.visited[i]; p != here && w.has(p) {
			return i
		}
	}
	return -1
}

// has is whether p is open in w.
func (w *window) has(p *pane) bool {
	return w.find(p.tab.id) == p.tab && slices.Contains(p.tab.panes(), p)
}

// goBack shows the pane that the user was at before, or after for 1.
func (w *window) goBack(n int) {
	i := w.placeBeside(n)
	if i < 0 {
		mygo.Shell.Beep()
		return
	}
	w.at = i
	p := w.visited[i]
	if t := p.tab; t.zoomed.Peek() && t.focus.Peek() != p {
		t.zoomed.Set(false)
	}
	p.tab.focus.Set(p) // before its view is made
	w.show(p.tab)
	w.focusPane(p)
}

// movePane puts p into another tab, to the right of its focused pane, or in a
// tab of its own after p's for nil. What runs in it goes on.
func (w *window) movePane(p *pane, to *tab) {
	from := p.tab
	if to == from || to == nil && len(from.panes()) == 1 || !w.has(p) {
		return
	}
	if len(from.panes()) == 1 {
		w.dropTab(from)
	} else {
		w.takeOut(p)
	}
	if to != nil {
		beside := to.focus.Peek()
		to.focus.Set(p)
		w.putBeside(beside, p, !w.fits(beside, false) && w.fits(beside, true))
		w.show(to)
		return
	}
	t := w.blankTab(from.group)
	p.tab = t
	w.addTab(t, &layout{pane: p})
	in := tabsIn(w.tabs.Peek(), from.group)
	if i := slices.Index(in, from); i >= 0 && i+1 < len(in) && in[i+1] != t {
		w.placeTab(t, from.group, in[i+1])
	}
}

// fits is whether p has the room for two panes, as its tab shows or would.
func (w *window) fits(p *pane, vertical bool) bool {
	size := w.c.Size().Peek()
	width, height := size.Width-2*cardMargin, size.Height-2*cardMargin
	if w.sidebar.Peek() {
		width -= w.sidebarSize()
	}
	for _, r := range p.tab.layout.Peek().places(place{w: 1, h: 1}) {
		if r.p == p {
			if vertical {
				return r.h*height >= 2*paneMinHeight+paneGap
			}
			return r.w*width >= 2*paneMinWidth+paneGap
		}
	}
	return false
}

// spans is how many panes l has in a row, or in a column when vertical.
func (l *layout) spans(vertical bool) int {
	if l.pane != nil {
		return 1
	}
	a, b := l.first.spans(vertical), l.second.spans(vertical)
	if l.vertical == vertical {
		return a + b
	}
	return max(a, b)
}

// equalize gives the panes of l the same room, as far as their places allow.
func (l *layout) equalize() {
	if l.pane != nil {
		return
	}
	a, b := l.first.spans(l.vertical), l.second.spans(l.vertical)
	l.percent.Set(100 * float32(a) / float32(a+b))
	l.first.equalize()
	l.second.equalize()
}

// equalizePanes gives the panes of t the same room.
func (t *tab) equalizePanes() {
	t.zoomed.Set(false)
	t.layout.Peek().equalize()
}

// moveTargets are the tabs that p can move to.
func (w *window) moveTargets(p *pane) []*tab {
	return slices.DeleteFunc(w.ordered(), func(t *tab) bool { return t == p.tab })
}

// moveActions are the palette's lines that move the focused pane.
func (w *window) moveActions() []action {
	t := w.find(w.selected.Peek())
	if t == nil {
		return nil
	}
	p := t.focus.Peek()
	var out []action
	if len(t.panes()) > 1 {
		out = append(out, action{id: "move-new", title: "New Tab", section: sectionMove, icon: plusIcon, run: func() { w.movePane(p, nil) }})
	}
	for _, o := range w.moveTargets(p) {
		a := tabAction(o, "", func() { w.movePane(p, o) })
		a.id, a.section = "move-"+a.id, sectionMove
		out = append(out, a)
	}
	return out
}

// chooseMove shows the palette with the places that the focused pane can move
// to alone.
func (w *window) chooseMove(*pane) {
	w.section = sectionMove
	w.palette.Set(true)
}

// moveMenu adds the places that p can move to to its context menu.
func (w *window) moveMenu(m *ui.Menu, p *pane) {
	own := len(p.tab.panes()) > 1
	to := w.moveTargets(p)
	if !own && len(to) == 0 {
		return
	}
	m.Submenu("Move Pane to", func(m *ui.Menu) {
		if own {
			m.Item("New Tab").OnClick(func() { w.movePane(p, nil) })
			if len(to) > 0 {
				m.Separator()
			}
		}
		for _, t := range to {
			label := t.name()
			if dir := t.dir(); dir != "" {
				label = fmt.Sprintf("%s (%s)", label, folderName(dir))
			}
			m.Item(label).OnClick(func() { w.movePane(p, t) })
		}
	})
}
