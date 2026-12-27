package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

func TestMain(m *testing.M) {
	mygo.Use(updater.Plugin) // for the menu
	os.Exit(m.Run())
}

// opened is a window drawn off the screen, whose shells run.
type opened struct {
	*window
	tt *ui.Tester
	t  *testing.T
}

// keep is whether the windows that open makes have a server keep their shells.
var keep bool

// open opens a window, with what restored has.
func open(t *testing.T, restored *savedWindow) *opened {
	t.Helper()
	if !keep {
		mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	}
	current = defaults
	current.Shell = "/bin/sh"  // the user's own may take its time
	current.KeepRunning = keep // most run their shells themselves
	current.HideTools = true
	menuBar = newMenuBar()
	w := &window{
		tabs: ui.NewSignalFunc([]*tab(nil), nil), groups: ui.NewSignalFunc([]*group(nil), nil), usage: ui.NewSignalFunc([]usage(nil), nil),
		selected: ui.NewSignal(""), sidebar: ui.NewSignal(true), palette: ui.NewSignal(false), drafting: ui.NewSignal(false),
		overview: ui.NewSignal(false), agents: ui.NewSignalFunc([]agentRow(nil), slices.Equal[[]agentRow]), clock: ui.NewSignal(time.Time{}),
		repo: ui.NewSignal[*repository](nil), making: ui.NewSignal(""),
		prefs: ui.NewSignal(current), contrast: ui.NewSignal(false), trading: ui.NewSignal(false), slot: ui.NewSignal(slot{}), held: ui.NewSignal[any](nil),
		sidebarWidth: ui.NewSignal[float32](sidebarUsual), resizing: ui.NewSignal(false), dragging: ui.NewSignal(false),
		sliding: ui.NewSignal(false), looks: make(chan struct{}, 1), restored: restored,
	}
	o := &opened{window: w, t: t, tt: ui.NewTesterWith(w.view, 1100, 700, ui.TesterOptions{Dark: os.Getenv("DARK") == "1"})}
	o.tt.SetTitleBar(ui.TitleBar{Height: 48, Left: 80, Bottom: 48})
	o.tt.Frame()
	done := make(chan struct{})
	go w.watchTools(done)
	t.Cleanup(func() {
		close(done)
		w.closed = true
		for _, tab := range w.tabs.Peek() {
			for _, p := range tab.panes() {
				p.term.Close()
			}
		}
		o.tt.Close()
	})
	return o
}

// until draws frames until ok, and fails the test when it never is.
func (o *opened) until(what string, ok func() bool) {
	o.t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		o.tt.Frame()
		if ok() {
			o.tt.Frame()
			return
		}
	}
	o.t.Fatalf("never happened: %s", what)
}

// says runs echo in p and waits for its output.
func (o *opened) says(p *pane, text string) {
	o.t.Helper()
	o.until("a prompt", func() bool { return strings.TrimSpace(p.term.Text()) != "" })
	p.term.Send([]byte("echo " + text + "\r"))
	o.until("the output "+text, func() bool { return strings.Count(p.term.Text(), text) == 2 })
}

func TestPanes(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	first := tab.focus.Peek()
	o.says(first, "first")
	o.splitPane(first, false)
	second := tab.focus.Peek()
	o.until("the focus on the new pane", func() bool { return second != first && second.view.Focused() })
	o.says(second, "second")
	o.splitPane(second, true)
	third := tab.focus.Peek()
	o.until("the third pane", func() bool { return len(tab.panes()) == 3 && third.view.Focused() })

	a, b, c := first.view.Bounds(), second.view.Bounds(), third.view.Bounds()
	if b.X < a.X+a.W || c.X != b.X || c.Y < b.Y+b.H {
		t.Errorf("the panes are at %v, %v and %v", a, b, c)
	}

	o.stepPane(tab, 1)
	o.until("the focus around the end", first.view.Focused)
	cols, _ := first.term.Size()
	tab.zoomPane()
	o.until("the zoomed pane", func() bool { n, _ := first.term.Size(); return n > cols && first.view.Focused() })
	tab.zoomPane()
	o.until("all the panes", func() bool { n, _ := first.term.Size(); return n == cols && first.view.Focused() })

	c = third.view.Bounds()
	o.tt.ClickAt(ui.Point{X: c.X + 40, Y: c.Y + 40})
	o.until("the focus where the click is", func() bool { return tab.focus.Peek() == third && third.view.Focused() })
	o.tt.Drag(ui.Point{X: c.X - 1 - paneGap/2, Y: c.Y + 40}, ui.Point{X: c.X - 100, Y: c.Y + 40})
	o.until("the divider's move", func() bool { return third.view.Bounds().X < c.X-90 && third.view.Focused() })

	third.term.Send([]byte("exit\r"))
	o.until("the end of the third pane", func() bool { return len(tab.panes()) == 2 && second.view.Focused() })
	o.closePane(first)
	o.until("one pane", func() bool { return tab.focus.Peek() == second && !tab.split() })
	if !strings.Contains(second.term.Text(), "second") {
		t.Error("the pane left lost its text")
	}
	o.closePane(second)
	o.until("the end of the tab", func() bool { return len(o.tabs.Peek()) == 0 })
}

func TestFind(t *testing.T) {
	o := open(t, nil)
	p := o.tabs.Peek()[0].focus.Peek()
	o.says(p, "needle")
	o.startFind(p)
	o.until("the find bar", func() bool { return p.find.field != nil && p.find.field.Focused() })
	o.tt.Type("NEEDLE")
	o.until("two matches", func() bool { return found(p.find.status.Peek()) == "1 of 2" })
	o.tt.Key(0, ui.KeyEnter)
	o.until("the next match", func() bool { return found(p.find.status.Peek()) == "2 of 2" })
	o.tt.Key(ui.Shift, ui.KeyEnter)
	o.until("the match before", func() bool { return found(p.find.status.Peek()) == "1 of 2" })
	o.tt.Type("x")
	o.until("no match", func() bool { return found(p.find.status.Peek()) == "No matches" })
	o.tt.Key(0, ui.KeyEscape)
	o.until("the terminal's focus", func() bool { return !p.find.open.Peek() && p.view.Focused() })
	if text := p.term.Text(); strings.Contains(text, "NEEDLE") {
		t.Errorf("the query went to the shell: %q", text)
	}
}

func TestSession(t *testing.T) {
	dir, project := t.TempDir(), t.TempDir()
	want := savedWindow{Groups: []savedGroup{
		{Name: "calm-reef", Color: "Red", Tabs: []savedTab{
			{Name: "Server", Pinned: true, Muted: true, Panes: savedLayout{Dir: dir}},
			{Shown: true, Focus: 1, Panes: savedLayout{
				Percent: 30, First: &savedLayout{Dir: dir}, Second: &savedLayout{
					Vertical: true, Percent: 60, First: &savedLayout{Dir: project}, Second: &savedLayout{Dir: dir},
				},
			}},
		}},
		{Name: "old", Closed: true, Tabs: []savedTab{{Panes: savedLayout{Dir: dir}}}},
	}}
	o := open(t, &want)
	o.until("the shown tab's focus", func() bool {
		tab := o.find(o.selected.Peek())
		return tab != nil && tab.panes()[1].view.Focused()
	})
	got, _ := json.Marshal(o.saved())
	if text, _ := json.Marshal(want); string(got) != string(text) {
		t.Errorf("restored\n%s\nfrom\n%s", got, text)
	}
}

func TestSessionWithoutFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	o := open(t, &savedWindow{Groups: []savedGroup{{Name: "gone", Path: "/no/such/project", Tabs: []savedTab{{Focus: 9, Panes: savedLayout{Dir: "/no/such/folder"}}}}}})
	tabs := o.tabs.Peek()
	if len(tabs) != 1 || tabs[0].dir() != home || tabs[0].group.isProject() {
		t.Errorf("%d tabs", len(tabs))
	}
}

func TestKeeper(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	names := func() (out []string) {
		for _, s := range loadSession() {
			out = append(out, s.Groups[0].Name)
		}
		return out
	}
	state := func(name string) string { return `{"groups":[{"name":"` + name + `"}]}` }
	is := func(want ...string) {
		t.Helper()
		if got := strings.Join(names(), " "); got != strings.Join(want, " ") {
			t.Errorf("kept %q, not %q", got, want)
		}
	}
	var k keeper
	a, b := &window{}, &window{}
	k.keep(a, state("a"))
	k.keep(b, state("b"))
	k.close(a)
	is("b")
	k.close(b) // Relay quits with it
	is("b")
	k.keep(a, state("c")) // or another opens
	k.write()
	is("c")
	k.finish()
	k.keep(a, state("d")) // its shells ending
	k.close(a)
	is("c")
}

func TestProgram(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	p := tab.focus.Peek()
	o.says(p, "ready")
	p.term.Send([]byte("/usr/bin/top\r"))
	o.until("the program's name", func() bool { return tab.name() == "top" })
	p.term.Send([]byte("q"))
	o.until("the shell's name", func() bool { return tab.name() == "sh" })
}

func TestSettings(t *testing.T) {
	o := open(t, nil)
	v := current
	v.FontSize = 20
	v.Cursor = settings.CursorBar
	before := o.tabs.Peek()[0].focus.Peek()
	o.until("a size", func() bool { n, _ := before.term.Size(); return n > 80 })
	cols, _ := before.term.Size()
	before.apply(v, current)
	o.until("a larger text", func() bool { n, _ := before.term.Size(); return n < cols })
}

func TestPalette(t *testing.T) {
	o := open(t, nil)
	p := o.tabs.Peek()[0].focus.Peek()
	o.until("the terminal's focus", p.view.Focused)
	// chosen is the line selected, which assistive technology reads as
	// focused though the field has the focus.
	chosen := func() string {
		var selected, read []string
		for _, a := range o.tt.AccessAll() {
			if a.Role == ui.RoleListItem && a.Selected {
				selected = append(selected, a.Name)
			}
			if a.Focused {
				read = append(read, a.Name)
			}
		}
		if len(selected) != 1 || !slices.Equal(read, selected) {
			t.Errorf("%q are selected, and %q read", selected, read)
			return ""
		}
		return selected[0]
	}
	is := func(what, want string) {
		t.Helper()
		o.tt.Frame()
		if got := chosen(); got != want {
			t.Errorf("%s chose %q, not %q", what, got, want)
		}
	}
	middle := func(name string) ui.Point {
		a, ok := o.tt.AccessNamed(name)
		if !ok {
			t.Fatalf("no line %q", name)
		}
		return ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2}
	}

	o.openPalette()
	o.tt.Advance(time.Second)
	still := middle("Copy Path")
	o.openPalette()
	o.tt.Advance(time.Second)
	o.tt.MoveTo(still)
	o.openPalette()
	o.tt.Advance(time.Second)
	is("opening under the pointer", "New Tab")

	all := o.actions()
	last := all[len(all)-1].title
	o.tt.Key(0, ui.KeyUp)
	is("Up from the first", last)
	o.tt.Key(0, ui.KeyDown)
	is("Down from the last", "New Tab")
	o.tt.Key(ui.Super, ui.KeyDown)
	o.tt.Advance(time.Second)
	is("Command-Down", last)
	o.tt.Key(ui.Super, ui.KeyUp)
	o.tt.Advance(time.Second)
	is("Command-Up", "New Tab")

	o.tt.MoveTo(middle("New Window"))
	is("the pointer", "New Window")
	o.tt.Key(0, ui.KeyDown)
	is("Down from the pointer's", "Add Project…")

	o.tt.Type("nothing like it")
	o.tt.Key(0, ui.KeyDown)
	o.tt.Key(0, ui.KeyEnter)
	if said := o.tt.Announcements(); !o.palette.Peek() || len(said) == 0 || said[len(said)-1] != "No results" {
		t.Errorf("without results it said %q", said)
	}
	o.tt.Key(0, ui.KeyEscape)
	o.until("the terminal's focus back", func() bool { return !o.palette.Peek() && p.view.Focused() })

	o.openPalette()
	o.tt.Advance(time.Second)
	o.tt.Type("hide side")
	is("typing", "Hide Sidebar")
	o.tt.Key(0, ui.KeyEnter)
	o.until("the command", func() bool { return !o.palette.Peek() && !o.sidebar.Peek() })
}

// TestTabsAndSessions has the plus button open a tab beside the one shown, and
// New Session one in a group of its own, and folds a session away.
func TestTabsAndSessions(t *testing.T) {
	o := open(t, nil)
	first := o.tabs.Peek()[0]
	o.newTab(nil)
	if n := len(tabsIn(o.tabs.Peek(), first.group)); n != 2 || len(o.groups.Peek()) != 1 {
		t.Fatalf("New Tab: %d tabs in the session, of %d sessions", n, len(o.groups.Peek()))
	}
	o.newSession()
	shown := o.find(o.selected.Peek())
	if len(o.groups.Peek()) != 2 || shown.group == first.group {
		t.Fatalf("New Session: %d sessions", len(o.groups.Peek()))
	}
	menu := func(at, want string) {
		t.Helper()
		if err := o.tt.RightClick(at); err != nil {
			t.Fatal(at, err)
		}
		if got := strings.Join(o.tt.Menu(), ", "); got != want {
			t.Errorf("the menu of %s: %s", at, got)
		}
		o.tt.CloseMenu()
	}
	o.tt.Advance(time.Second) // for the new rows to be there
	menu("New Tab", "New Tab, New Session, -, New Tab from Template…, Add Project…")
	menu(shown.group.name.Peek(), "New Tab in Session, -, Rename Session…, Color, -, Move Session Up, Move Session Down, -, Close Session")
	o.shiftGroup(shown.group, -1)
	if o.groups.Peek()[0] != shown.group || !o.trading.Peek() {
		t.Error("the session did not glide up")
	}
	o.tt.Advance(time.Second)
	if o.trading.Peek() {
		t.Error("the rows still glide")
	}
}

// A group without tabs is as high open as closed.
func TestEmptyGroupKeepsItsHeight(t *testing.T) {
	o := open(t, nil)
	empty, below := o.addGroup("empty", ""), o.addGroup("below", "")
	o.tt.Advance(time.Second)
	at := below.row.LayoutBounds().Y
	for _, is := range []bool{false, true} {
		empty.open.Set(is)
		for range 20 {
			o.tt.Advance(30 * time.Millisecond)
			if y := below.row.LayoutBounds().Y; y != at {
				t.Fatalf("the group below went from %v to %v with open %v", at, y, is)
			}
		}
	}
}

// An icon moves as the pointer comes to it, and rests again by itself.
func TestIconsMove(t *testing.T) {
	lit := ui.NewSignal(false)
	tt := ui.NewTesterWith(func() { drawIcon(func() *ui.SVG { return bellIcon }, iconSize, lit.Get) }, 32, 32, ui.TesterOptions{})
	defer tt.Close()
	picture := func() string {
		var b bytes.Buffer
		_ = png.Encode(&b, tt.Image())
		return b.String()
	}
	tt.Frame()
	rest := picture()
	lit.Set(true)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if picture() == rest {
		t.Error("the icon stands still")
	}
	for range 40 {
		tt.Advance(50 * time.Millisecond)
	}
	if picture() != rest {
		t.Error("the icon doesn't come to rest")
	}
}
