package main

import (
	"math"
	"testing"
)

func TestReopen(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	first := tab.focus.Peek()
	o.splitPane(first, false)
	second := tab.focus.Peek()
	o.tt.Frame()
	o.splitPane(second, true)
	third := tab.focus.Peek()
	third.dir.Set("/usr/lib")
	tab.layout.Peek().second.percent.Set(30)
	third.talk.Set(talk{claudeName, "0a1b2c3d-0000-4000-8000-000000000000"})

	o.closePane(third)
	o.closePane(first)
	o.reopen() // the first, on the left
	o.reopen() // and the third, below the second
	l := tab.layout.Peek()
	if l.vertical || l.first.pane == nil || !l.second.vertical || l.second.first.pane != second || l.second.percent.Peek() != 30 {
		t.Fatalf("the layout is %+v", l)
	}
	back := l.second.second.pane
	if back.dir.Peek() != "/usr/lib" || back.pending != "claude --resume 0a1b2c3d-0000-4000-8000-000000000000" || tab.focus.Peek() != back {
		t.Errorf("came back in %q to run %q", back.dir.Peek(), back.pending)
	}
	back.pending = "" // not to run it

	o.newTab(nil)
	tab.custom.Set("work")
	name := tab.group.name.Peek()
	o.closeTab(tab.id)
	o.reopen()
	all := o.ordered()
	if len(all) != 2 || all[0].custom.Peek() != "work" || all[0].group.name.Peek() != name || len(all[0].panes()) != 3 || o.selected.Peek() != all[0].id {
		t.Errorf("the tab came back as %+v", all[0])
	}
	for _, p := range all[0].panes() {
		p.pending = ""
	}
	if o.canReopen() {
		t.Error("there is more to reopen")
	}
}

func TestBackAndForward(t *testing.T) {
	o := open(t, nil)
	first := o.tabs.Peek()[0].focus.Peek()
	o.splitPane(first, false)
	second := first.tab.focus.Peek()
	o.tt.Frame()
	o.newTab(nil)
	o.tt.Frame()
	third := o.tabs.Peek()[1].focus.Peek()
	at := func(p *pane) func() bool {
		return func() bool { return o.selected.Peek() == p.tab.id && p.tab.focus.Peek() == p }
	}
	o.goBack(-1)
	o.until("the second pane", at(second))
	o.goBack(-1)
	o.until("the first pane", at(first))
	if o.placeBeside(-1) >= 0 {
		t.Error("there is one before the first")
	}
	o.goBack(1)
	o.until("the second pane again", at(second))
	o.closePane(second)
	o.tt.Frame()
	o.goBack(1)
	o.until("the third pane", at(third))
}

func TestMovePane(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	first := tab.focus.Peek()
	o.says(first, "stays")
	o.splitPane(first, false)
	second := tab.focus.Peek()
	o.movePane(first, nil)
	o.until("two tabs", func() bool { return len(o.tabs.Peek()) == 2 && first.view.Focused() })
	if first.tab == tab || first.tab.group != tab.group || len(tab.panes()) != 1 {
		t.Error("the pane is not in a tab of its own")
	}
	o.movePane(second, first.tab)
	o.until("one tab", func() bool { return len(o.tabs.Peek()) == 1 && second.view.Focused() })
	if panes := first.tab.panes(); len(panes) != 2 || second.tab != first.tab {
		t.Error("the panes are not together")
	}
	o.says(first, "still")

	o.splitPane(second, false)
	l := first.tab.layout.Peek()
	l.percent.Set(80)
	first.tab.equalizePanes()
	if a, b := l.percent.Peek(), l.second.percent.Peek(); math.Abs(float64(a)-100.0/3) > 0.1 || b != 50 {
		t.Errorf("the parts are %v and %v", a, b)
	}
}
