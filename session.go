package main

import (
	"encoding/json"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

// The windows as the next launch brings them back: their groups, tabs and
// panes. Those whose shells the server kept show them as they are. Of the
// others the shells start again in the folders they were in, and the agents go
// on with their conversations.
type (
	savedWindow struct {
		Groups []savedGroup `json:"groups"`
	}
	savedGroup struct {
		Name   string     `json:"name"`
		Path   string     `json:"path,omitempty"`
		Color  string     `json:"color,omitempty"`
		Closed bool       `json:"closed,omitempty"`
		Tabs   []savedTab `json:"tabs,omitempty"`
	}
	savedTab struct {
		// Name is the one the user gave it.
		Name   string `json:"name,omitempty"`
		Pinned bool   `json:"pinned,omitempty"`
		Muted  bool   `json:"muted,omitempty"`
		// Shown is whether it is the one the window shows.
		Shown bool `json:"shown,omitempty"`
		// Focus is the index of the focused pane.
		Focus int         `json:"focus,omitempty"`
		Panes savedLayout `json:"panes"`
	}
	// savedLayout is a pane in Dir, or two layouts (see layout). Command is
	// what runs in the pane, which only a template has. Agent and Conversation
	// are what an agent there was at (see talk), and Shell the ID of the shell
	// that the server keeps (see server.go).
	savedLayout struct {
		Dir          string       `json:"dir,omitempty"`
		Shell        string       `json:"shell,omitempty"`
		Command      string       `json:"command,omitempty"`
		Agent        string       `json:"agent,omitempty"`
		Conversation string       `json:"conversation,omitempty"`
		Vertical     bool         `json:"vertical,omitempty"`
		Percent      float32      `json:"percent,omitempty"`
		First        *savedLayout `json:"first,omitempty"`
		Second       *savedLayout `json:"second,omitempty"`
	}
)

// saved is w as it is now. In an effect, it follows it.
func (w *window) saved() savedWindow {
	var out savedWindow
	all, shown := w.tabs.Get(), w.selected.Get()
	for _, g := range w.groups.Get() {
		sg := savedGroup{Name: g.name.Get(), Path: g.path, Color: g.color.Get(), Closed: !g.open.Get()}
		for _, t := range tabsIn(all, g) {
			l := t.layout.Get()
			sg.Tabs = append(sg.Tabs, savedTab{
				Name: t.custom.Get(), Pinned: t.pinned.Get(), Muted: t.muted.Get(), Shown: t.id == shown,
				Focus: max(slices.Index(l.panes(), t.focus.Get()), 0), Panes: *l.saved(),
			})
		}
		out.Groups = append(out.Groups, sg)
	}
	return out
}

func (l *layout) saved() *savedLayout {
	if l.pane != nil {
		p, talk := l.pane, l.pane.talk.Get()
		out := &savedLayout{Dir: p.dir.Get(), Agent: talk.agent, Conversation: talk.id}
		if p.link != nil {
			out.Shell = p.link.id
		}
		return out
	}
	return &savedLayout{Vertical: l.vertical, Percent: l.percent.Get(), First: l.first.saved(), Second: l.second.saved()}
}

// restore brings back the groups and tabs of s in a new window. Projects
// removed since come back as groups when they had tabs.
func (w *window) restore(s savedWindow) {
	projects := loadProjects()
	var shown *tab
	for _, sg := range s.Groups {
		isProject := slices.ContainsFunc(projects, func(p project) bool { return sg.Path != "" && p.Path == sg.Path })
		var g *group
		if isProject {
			g = w.addProject(sg.Path)
		} else if len(sg.Tabs) > 0 {
			name := sg.Name
			if name == "" {
				name = w.randomName()
			}
			g = w.addGroup(name, "")
			g.color.Set(sg.Color)
		} else {
			continue
		}
		for i, st := range sg.Tabs {
			if i > 0 && sg.Name == "" && !isProject {
				g = w.addGroup(w.randomName(), "") // an earlier Relay had them in one without a name
			}
			t := w.blankTab(g)
			l := w.restoreLayout(t, &st.Panes)
			if l == nil {
				continue
			}
			panes := l.panes()
			t.layout, t.focus = ui.NewSignal(l), ui.NewSignal(panes[min(max(st.Focus, 0), len(panes)-1)])
			t.custom.Set(st.Name)
			t.pinned.Set(st.Pinned)
			t.muted.Set(st.Muted)
			w.tabs.Set(append(slices.Clone(w.tabs.Peek()), t))
			if shown == nil || st.Shown {
				shown = t
			}
		}
		g.open.Set(!sg.Closed)
	}
	w.dropEmptyGroups()
	if shown != nil {
		w.selected.Set(shown.id)
	}
}

// restoreLayout starts the shells of s for t, and returns nil when none
// can.
func (w *window) restoreLayout(t *tab, s *savedLayout) *layout {
	if s == nil {
		return nil
	}
	if s.First == nil || s.Second == nil {
		dir, last := s.Dir, talk{s.Agent, s.Conversation}
		if s.Shell != "" { // still running, unless the Mac restarted since
			if p := w.startPane(t, start{dir: dir, shell: s.Shell}); p != nil {
				p.talk.Set(last)
				return &layout{pane: p}
			}
		}
		if !isFolder(dir) { // gone, or on a disk that is not here
			dir, _ = os.UserHomeDir()
			last = talk{} // agents find them by the folder
		}
		if p := w.newPane(t, dir); p != nil {
			if last.command() != "" && current.RestoreAgents {
				w.resumes(p, last)
			} else {
				w.run(p, s.Command)
			}
			return &layout{pane: p}
		}
		return nil
	}
	first, second := w.restoreLayout(t, s.First), w.restoreLayout(t, s.Second)
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}
	percent := s.Percent
	if percent <= 0 || percent >= 100 {
		percent = 50
	}
	return &layout{vertical: s.Vertical, first: first, second: second, percent: ui.NewSignal(percent)}
}

const sessionKey = "session"

// session keeps the windows for the next launch as they change.
var session keeper

// keeper is what session is: safe from any goroutine.
type keeper struct {
	mu      sync.Mutex
	windows []*keptWindow
	waiting bool
	// done is whether Relay is quitting: the windows closing now come back.
	done bool
}

type keptWindow struct {
	w     *window
	state json.RawMessage
	// closed is whether it is closed. The last one stays until another
	// opens, as Relay quits with it.
	closed bool
}

// keep takes the state of w, to be written in a moment.
func (k *keeper) keep(w *window, state string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.done {
		return
	}
	i := slices.IndexFunc(k.windows, func(o *keptWindow) bool { return o.w == w })
	if i < 0 {
		k.windows = slices.DeleteFunc(k.windows, func(o *keptWindow) bool { return o.closed })
		i = len(k.windows)
		k.windows = append(k.windows, &keptWindow{w: w})
	}
	if k.windows[i].closed {
		return // its shells ending
	}
	k.windows[i].state = json.RawMessage(state)
	if !k.waiting {
		k.waiting = true
		time.AfterFunc(500*time.Millisecond, k.write)
	}
}

// close forgets w as the user closes it, unless it is the last one.
func (k *keeper) close(w *window) {
	k.mu.Lock()
	if !k.done {
		open := 0
		for _, o := range k.windows {
			if o.w == w {
				o.closed = true
			} else if !o.closed && !o.w.isQuick() {
				open++
			}
		}
		if open > 0 {
			k.windows = slices.DeleteFunc(k.windows, func(o *keptWindow) bool { return o.closed })
		}
	}
	k.mu.Unlock()
	k.write()
}

// last is whether w is the only window left, whose closing quits Relay.
func (k *keeper) last(w *window) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !slices.ContainsFunc(k.windows, func(o *keptWindow) bool { return o.w != w && !o.closed && !o.w.isQuick() })
}

// quits is whether Relay is quitting.
func (k *keeper) quits() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.done
}

// finish writes the windows a last time, as Relay quits.
func (k *keeper) finish() {
	k.mu.Lock()
	k.done = true
	k.mu.Unlock()
	k.write()
}

func (k *keeper) write() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.waiting = false
	states := []json.RawMessage{}
	for _, o := range k.windows {
		if o.w.isQuick() {
			_ = preferences.Set(quickKey, o.state)
			continue
		}
		states = append(states, o.state)
	}
	_ = preferences.Set(sessionKey, states)
}

// loadSession returns the windows of the last launch.
func loadSession() []savedWindow {
	var states []json.RawMessage
	preferences.Get(sessionKey, &states)
	var out []savedWindow
	for _, state := range states {
		var s savedWindow
		if json.Unmarshal(state, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}
