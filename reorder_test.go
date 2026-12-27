package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDragRows(t *testing.T) {
	o := open(t, nil)
	o.newTab(nil)
	o.newTab(nil)
	first := o.groups.Peek()[0]
	o.newSession()
	second := o.groups.Peek()[1]
	o.tt.Advance(time.Second)
	in := func(g *group) []*tab { return tabsIn(o.tabs.Peek(), g) }
	mid := func(el ui.Element) ui.Point {
		b := el.Bounds()
		return ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	}
	drag := func(from, to ui.Point) {
		t.Helper()
		o.tt.Drag(from, to)
		o.tt.Advance(time.Second)
		if o.slot.Peek().shown || o.held.Peek() != nil {
			t.Error("the line stays after the drop")
		}
	}
	a, b, c := in(first)[0], in(first)[1], in(first)[2]
	is := func(what string, g *group, want ...*tab) {
		t.Helper()
		if !slices.Equal(in(g), want) {
			t.Errorf("%s: the tabs are not in the order of the drop", what)
		}
	}
	chosen := o.selected.Peek()

	above := mid(a.row)
	above.Y -= itemHeight / 2
	drag(mid(c.row), above)
	is("the last to the top", first, c, a, b)
	near := mid(c.row)
	near.X += 30
	drag(mid(c.row), near)
	is("a tab on itself", first, c, a, b)

	// A pinned tab stays above the others.
	o.pin(c)
	o.tt.Advance(time.Second)
	above = mid(c.row)
	above.Y -= itemHeight / 2
	drag(mid(b.row), above)
	is("over a pinned one", first, c, b, a)

	if o.selected.Peek() != chosen {
		t.Error("a drag chooses the tab")
	}

	d := in(second)[0]
	below := mid(d.row)
	below.Y += itemHeight / 2
	drag(mid(a.row), below)
	is("to another session", second, d, a)
	is("from it", first, c, b)

	// The sessions trade places, and one goes with its last tab.
	top := mid(first.row)
	top.Y -= groupHeight / 2
	drag(mid(second.row), top)
	if o.groups.Peek()[0] != second {
		t.Error("the session did not move up")
	}
	first.open.Set(false)
	o.tt.Advance(time.Second)
	drag(mid(a.row), mid(first.row))
	is("on a closed session", first, c, b, a)
	drag(mid(d.row), mid(first.row)) // on that of an open one
	if g := o.groups.Peek(); len(g) != 1 || g[0] != first {
		t.Error("the empty session stays")
	}
}
