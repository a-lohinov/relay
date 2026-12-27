package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// slot is where in the sidebar what the pointer drags would go: a tab in
// group, before the tab before or at its end, and a group before group, or
// after all while that is nil.
type slot struct {
	shown  bool
	tab    bool
	group  *group
	before *tab
}

// slotted is whether what is dragged would go to at.
func (w *window) slotted(at slot) bool {
	at.shown = true
	return w.slot.Get() == at
}

// slotLine shows where what is dragged would go: a line on the top edge of
// what it is in, a little lower by y.
func (w *window) slotLine(at slot, y float32) {
	ui.Show(func() bool { return w.slotted(at) }, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(itemInset), s.Right(endInset), s.Top(y), s.Height(2), s.Radius(1), s.Background(colorPrimary),
			ui.Animate(quick), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
		)
	})
}

// dragged makes row a source of v. What follows the pointer is a copy of it,
// raised over the others, and v itself is dimmed (see stays).
func (w *window) dragged(row ui.Element, v any) {
	row.Drag(v).OnDragging(func(on bool) {
		if on {
			w.held.Set(v)
			return
		}
		w.held.Set(nil)
		w.slot.Set(slot{})
	}).Style(s.Dynamic(func() s.Attr {
		if w.held.Get() == v {
			return s.Of(s.Background(raisedColor), s.TextColor(colorPrimary))
		}
		return s.Attr{}
	}))
}

// stays dims v in its place while the pointer drags it.
func (w *window) stays(v any) s.Attr {
	return s.Dynamic(func() s.Attr {
		if w.held.Get() == v {
			return s.Opacity(0.35)
		}
		return s.Attr{}
	})
}

// takesRows has the sidebar's list take the tabs and the groups dragged over
// it.
func (w *window) takesRows(list ui.Element) {
	left := func(in bool) {
		if !in {
			w.slot.Set(slot{})
		}
	}
	list.OnDragMove(func(t *tab, at ui.Point) { w.slot.Set(w.tabSlot(t, at.Y)) }).
		OnDragOver(func(_ *tab, in bool) { left(in) }).
		OnDrop(func(t *tab, at ui.Point) {
			if to := w.tabSlot(t, at.Y); to.shown {
				w.placeTab(t, to.group, to.before)
			}
		}).
		OnDragMove(func(g *group, at ui.Point) { w.slot.Set(w.groupSlot(g, at.Y)) }).
		OnDragOver(func(_ *group, in bool) { left(in) }).
		OnDrop(func(g *group, at ui.Point) {
			if to := w.groupSlot(g, at.Y); to.shown {
				w.placeGroup(g, to.group)
			}
		})
}

// tabSlot is the place for t nearest to y, none for the one it has. Pinned
// tabs stay above the others of their group.
func (w *window) tabSlot(t *tab, y float32) slot {
	var best slot
	near := float32(0)
	try := func(at float32, to slot) {
		if d := abs(at - y); !best.shown || d < near {
			best, near = to, d
		}
	}
	for _, g := range w.groups.Peek() {
		if !g.row.Valid() {
			continue
		}
		title := g.row.Bounds()
		in := tabsIn(w.tabs.Peek(), g)
		if !g.open.Peek() {
			// On the title of a closed one.
			try(title.Y+title.H/2, slot{shown: true, tab: true, group: g})
			continue
		}
		pins := 0
		for _, o := range in {
			if o != t && o.pinned.Peek() {
				pins++
			}
		}
		edge, first := title.Y+title.H, true
		at := 0 // among the others
		for i := 0; i <= len(in); i++ {
			if at == pins || at > pins != t.pinned.Peek() {
				to := slot{shown: true, tab: true, group: g}
				if i < len(in) {
					to.before = in[i]
				}
				if first {
					// Its title takes it too.
					try(title.Y+title.H/2, to)
					first = false
				}
				try(edge, to)
			}
			if i < len(in) {
				if in[i] != t {
					at++
				}
				if in[i].row.Valid() {
					b := in[i].row.Bounds()
					edge = b.Y + b.H
				}
			}
		}
	}
	if best.group == t.group && best.group != nil {
		in := tabsIn(w.tabs.Peek(), t.group)
		if i := slices.Index(in, t); best.before == t || i+1 < len(in) && best.before == in[i+1] || i+1 == len(in) && best.before == nil {
			return slot{}
		}
	}
	return best
}

// groupSlot is the place for g nearest to y, none for the one it has.
func (w *window) groupSlot(g *group, y float32) slot {
	groups := w.groups.Peek()
	to := len(groups)
	for i, o := range groups {
		if !o.row.Valid() {
			continue
		}
		top := o.row.Bounds().Y
		end := top + groupHeight
		if tabs := tabsIn(w.tabs.Peek(), o); o.open.Peek() && len(tabs) > 0 && tabs[len(tabs)-1].row.Valid() {
			b := tabs[len(tabs)-1].row.Bounds()
			end = b.Y + b.H
		}
		if y < (top+end)/2 {
			to = i
			break
		}
	}
	if i := slices.Index(groups, g); to == i || to == i+1 {
		return slot{}
	}
	at := slot{shown: true}
	if to < len(groups) {
		at.group = groups[to]
	}
	return at
}

// placeTab moves t to g, before another tab of it or to its end. The shell
// stays in the folder it is in.
func (w *window) placeTab(t *tab, g *group, before *tab) {
	if t == before {
		return
	}
	if t.group != g {
		t.group = g
		g.open.Set(true)
	}
	tabs := slices.DeleteFunc(slices.Clone(w.tabs.Peek()), func(o *tab) bool { return o == t })
	at := slices.Index(tabs, before)
	if at < 0 {
		at = len(tabs)
	}
	w.trade()
	w.tabs.Set(slices.Insert(tabs, at, t))
	w.dropEmptyGroups()
}

// placeGroup moves g before another group, or after all for nil.
func (w *window) placeGroup(g, before *group) {
	if g == before {
		return
	}
	groups := slices.DeleteFunc(slices.Clone(w.groups.Peek()), func(o *group) bool { return o == g })
	at := slices.Index(groups, before)
	if at < 0 {
		at = len(groups)
	}
	w.orderGroups(slices.Insert(groups, at, g))
}

// orderGroups has the groups in a new order, in which projects come back.
func (w *window) orderGroups(groups []*group) {
	w.trade()
	w.groups.Set(groups)
	place := func(p project) int {
		return slices.IndexFunc(groups, func(g *group) bool { return g.path == p.Path })
	}
	saved := loadProjects()
	slices.SortStableFunc(saved, func(a, b project) int { return place(a) - place(b) })
	saveProjects(saved)
}
