package main

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"

	"relay/modules/settings"
)

// quickWindow is the window of the quick terminal, which comes over the other apps by
// its own key and goes as the user turns to something else. It is nil until it
// first shows. It has tabs and panes as the others, of its own.
var quickWindow *window

// quickKey is the preference that keeps it for the next launch.
const quickKey = "quick"

// toggleQuick shows the quick terminal on the display that the pointer is on,
// or hides it while it has the keyboard.
func toggleQuick() {
	if quickWindow != nil && quickWindow.win.IsVisible() && quickWindow.win.IsFocused() {
		quickWindow.win.Hide()
		return
	}
	at := quickPlace(mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea)
	if quickWindow == nil {
		var restored *savedWindow
		if saved := loadQuick(); current.RestoreTabs && len(saved.Groups) > 0 {
			restored = &saved
		}
		quickWindow = openWindowAs(restored, &at)
		return
	}
	quickWindow.win.SetBounds(at)
	quickWindow.win.Show()
	quickWindow.win.Focus()
	quickWindow.win.Update(func() {
		if len(quickWindow.tabs.Peek()) == 0 {
			quickWindow.newTab(nil)
		}
	})
}

// quickPlace is where the quick terminal goes in area, a display without its
// menu bar and Dock: under its top, in its middle.
func quickPlace(area mygo.Rectangle) mygo.Rectangle {
	const gap = 8
	r := mygo.Rectangle{Width: min(max(area.Width*2/3, 900), area.Width-2*gap), Height: min(max(area.Height/2, 420), area.Height-2*gap)}
	r.X, r.Y = area.X+(area.Width-r.Width)/2, area.Y+gap
	return r
}

// loadQuick returns the quick terminal of the last launch.
func loadQuick() savedWindow {
	var state json.RawMessage
	var out savedWindow
	if preferences.Get(quickKey, &state); len(state) > 0 {
		_ = json.Unmarshal(state, &out)
	}
	return out
}

// isQuick is whether w is the quick terminal.
func (w *window) isQuick() bool { return w.quick }

// ordinary are the open windows but the quick terminal.
func ordinary() []*window {
	var out []*window
	for _, w := range windows {
		if !w.isQuick() {
			out = append(out, w)
		}
	}
	return out
}

// startHotkeys takes the keys that show Relay and the quick terminal over the
// other apps, as the settings have them.
func startHotkeys() {
	startHotkey(current.Hotkey, toggleRelay)
	startHotkey(current.QuickHotkey, toggleQuick)
}

// ends is how many tabs have commands that end as Relay quits.
func (w *window) ends(all bool) int {
	n := 0
	for _, t := range w.tabs.Peek() {
		for _, p := range t.busy() {
			if all || p.link == nil {
				n++
				break
			}
		}
	}
	return n
}

// endAll is whether what the server keeps is to end as Relay quits.
var endAll bool

// quitAll quits Relay and ends what runs, as the user asks.
func quitAll() {
	endAll = true
	mygo.App.Quit()
}

// stopServer has the server end all it keeps.
func stopServer() {
	if conn, _, _, err := callServer(request{Do: "stop"}, false); err == nil {
		conn.Close()
	}
}

// adoptShells brings back the shells that the server keeps and no window has,
// as after Relay crashed before it kept where they were.
func adoptShells() {
	conn, _, a, err := callServer(request{Do: "list"}, false)
	if err != nil {
		return
	}
	conn.Close()
	onMain(func() {
		have := map[string]bool{}
		var add func(s *savedLayout)
		add = func(s *savedLayout) {
			if s != nil {
				have[s.Shell] = true
				add(s.First)
				add(s.Second)
			}
		}
		saved := loadQuick()
		for _, g := range saved.Groups {
			for _, t := range g.Tabs {
				add(&t.Panes)
			}
		}
		for _, w := range windows {
			for _, t := range w.tabs.Peek() {
				for _, p := range t.panes() {
					have[p.key] = true
				}
			}
		}
		var lost []shellState
		for _, st := range a.Shells {
			if !have[st.ID] && !st.Shown {
				lost = append(lost, st)
			}
		}
		if len(lost) == 0 || len(ordinary()) == 0 {
			return
		}
		w := lastWindow()
		w.win.Update(func() { w.adopt(lost) })
	})
}

// adopt adds a tab for each of the shells, in a group of their own.
func (w *window) adopt(shells []shellState) {
	shown := w.selected.Peek()
	g := w.addGroup("Recovered", "")
	for _, st := range shells {
		t := w.blankTab(g)
		if p := w.startPane(t, start{dir: st.Dir, shell: st.ID}); p != nil {
			w.addTab(t, &layout{pane: p})
		}
	}
	w.dropEmptyGroups()
	if w.find(shown) != nil {
		w.selected.Set(shown)
	}
}

// installed is whether an update waits for Relay to start again.
var installed bool

const (
	// unseenFlag starts Relay hidden, as it was before an update.
	unseenFlag = "--unseen"
	// unseenFor is how long no window shows before Relay restarts by itself.
	unseenFor = time.Minute
)

// restartUnseen starts Relay again into an update once the user has not seen it
// for a while and nothing would end by it.
func restartUnseen() {
	var since time.Time
	for {
		time.Sleep(10 * time.Second)
		onMain(func() {
			if !installed || !current.UpdateUnseen || !unseen() {
				since = time.Time{}
				return
			}
			if since.IsZero() {
				since = time.Now()
			}
			if time.Since(since) >= unseenFor {
				installed = false
				mygo.App.Relaunch(unseenFlag)
			}
		})
	}
}

// unseen is whether none of the windows shows and Relay can quit with nothing
// lost.
func unseen() bool {
	if len(windows) == 0 || !keeps(current) {
		return false
	}
	hidden := mygo.App.IsHidden()
	for win, w := range windows {
		if !hidden && win.IsVisible() && !win.IsMinimized() || w.asking || w.ends(false) > 0 {
			return false
		}
	}
	return !mygo.App.IsActive()
}

// updatesUnseen is whether v has updates install by themselves.
func updatesUnseen(v settings.Values) bool { return v.AutoUpdate && v.UpdateUnseen }
