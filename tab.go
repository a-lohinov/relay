package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// tab is one row of the sidebar: a shell running in a terminal, or several
// side by side in panes. It goes by the pane that has the focus.
type tab struct {
	id string
	// layout is how its panes share the room, focus the one with the
	// keyboard's focus, and zoomed whether that one takes all the room.
	layout *ui.Signal[*layout]
	focus  *ui.Signal[*pane]
	zoomed *ui.Signal[bool]
	// custom is the name the user gave it, "" for none; renaming shows a
	// field in place of the name.
	custom   *ui.Signal[string]
	renaming *ui.Signal[bool]
	// pinned keeps it above the others of its group. Muted, it neither
	// rings nor notifies. unread marks that it did since it was seen.
	pinned, muted, unread *ui.Signal[bool]
	// group is the group it is in. The window's tabs are set anew
	// as it changes, which the sidebar follows.
	group *group
	// row is its row in the sidebar while it shows.
	row ui.Element
}

// name is the name the user gave the tab, or that of its focused pane.
func (t *tab) name() string {
	if name := t.custom.Get(); name != "" {
		return name
	}
	return t.focus.Get().name()
}

// icon is the icon of the tab's focused pane.
func (t *tab) icon() *ui.SVG { return t.focus.Get().icon() }

// dir is the folder of the tab's focused pane, now.
func (t *tab) dir() string { return t.focus.Peek().dir.Peek() }

// newTab opens a tab after the others of g, or in a group of its own when nil,
// and shows it. In a project the shell starts in its folder. It runs
// on the main thread, in the window's view or its handlers.
func (w *window) newTab(g *group) {
	if g != nil && g.isProject() {
		dir := g.path
		if !isFolder(dir) {
			showError("Relay can’t find the project’s folder", fmt.Errorf("“%s” may have been moved or deleted. Remove the project from the sidebar, then add it again.", shortPath(dir)))
			return
		}
		usedProject(dir)
		w.newTabAt(g, dir)
		return
	}
	w.newTabAt(g, w.newTabFolder())
}

// newHomeTab opens a tab in the user's home folder, wherever the settings
// have the others start.
func (w *window) newHomeTab() {
	home, _ := os.UserHomeDir()
	w.newTabAt(nil, home)
}

// newTabAt is newTab with the shell starting in dir.
func (w *window) newTabAt(g *group, dir string) {
	t := w.blankTab(g)
	p := w.newPane(t, dir)
	if p == nil {
		return
	}
	t.layout, t.focus = ui.NewSignal(&layout{pane: p}), ui.NewSignal(p)
	if g == nil {
		t.group = w.addGroup(w.randomName(), "")
	}
	w.tabs.Set(append(slices.Clone(w.tabs.Peek()), t))
	t.group.open.Set(true)
	w.selected.Set(t.id)
}

// blankTab makes a tab without its panes yet.
func (w *window) blankTab(g *group) *tab {
	w.next++
	return &tab{
		id: fmt.Sprint(w.next), group: g, zoomed: ui.NewSignal(false),
		custom: ui.NewSignal(""), renaming: ui.NewSignal(false),
		pinned: ui.NewSignal(false), muted: ui.NewSignal(false), unread: ui.NewSignal(false),
	}
}

// newTabFolder is where the settings have new tabs start: the home folder
// when the one they name is gone.
func (w *window) newTabFolder() string {
	home, _ := os.UserHomeDir()
	dir := ""
	switch current.Folder {
	case settings.FolderCurrent:
		if t := w.find(w.selected.Peek()); t != nil {
			dir = t.dir()
		}
	case settings.FolderCustom:
		dir = current.CustomFolder
	}
	if !isFolder(dir) {
		return home
	}
	return dir
}

// requestClose closes the tab of id as the user asks, once they confirm it
// when a command runs in it.
func (w *window) requestClose(id string) {
	t := w.find(id)
	if t == nil {
		return
	}
	busy := t.busy()
	if !current.ConfirmClose || len(busy) == 0 {
		w.closeTab(id)
		return
	}
	detail := fmt.Sprintf("“%s” is still running. Closing the session ends it.", busy[0].name())
	if len(busy) > 1 {
		detail = fmt.Sprintf("Commands are still running in %d panes. Closing the session ends them.", len(busy))
	}
	w.confirm("Close this session?", detail, "Close Session", func() { w.closeTab(id) })
}

// busy returns how many of the tabs have a command running.
func (w *window) busy() int {
	n := 0
	for _, t := range w.tabs.Peek() {
		if len(t.busy()) > 0 {
			n++
		}
	}
	return n
}

// confirm asks the user, and runs fn when they choose action.
func (w *window) confirm(message, detail, action string, fn func()) {
	if w.asking {
		return
	}
	w.asking = true
	// The dialog blocks until it closes.
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageWarning, Message: message, Detail: detail,
			Buttons: []string{action, "Cancel"}, CancelButton: 1,
		})
		w.c.Post(func() {
			w.asking = false
			if err == nil && r.Button == 0 {
				fn()
			}
		})
	}()
}

// stillRunning says that n tabs have commands running, which what ends.
func stillRunning(n int, what string) string {
	if n == 1 {
		return "A command is still running in 1 session. " + what + " ends it."
	}
	return fmt.Sprintf("Commands are still running in %d sessions. %s ends them.", n, what)
}

// seen is whether the user looks at t.
func (w *window) seen(t *tab) bool {
	return w.win != nil && w.win.IsFocused() && w.selected.Peek() == t.id
}

// startRenaming shows a field in place of t's name in the sidebar.
func (w *window) startRenaming(t *tab) {
	w.setSidebar(true)
	t.group.open.Set(true)
	t.renaming.Set(true)
}

// bell answers a program's bell.
func (w *window) bell(t *tab) {
	if t.muted.Peek() {
		return
	}
	if !w.seen(t) {
		t.unread.Set(true)
	}
	if current.BellSound {
		mygo.Shell.Beep()
	}
	if current.BellBounce && !mygo.App.IsActive() {
		mygo.App.Dock.Bounce(false)
	}
}

// notify shows a notification a program in p sent, unless the user is
// looking at its tab. A click on it shows the pane.
func (w *window) notify(p *pane, title, body string) {
	t := p.tab
	if t.muted.Peek() || w.seen(t) {
		return
	}
	t.unread.Set(true)
	if !current.Notifications {
		return
	}
	if title == "" {
		title = p.name()
	}
	n := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body, Group: t.id})
	n.OnClick(func() {
		w.win.Show()
		w.win.Focus()
		w.win.Update(func() {
			if w.find(t.id) != nil {
				w.show(t)
				w.focusPane(p)
			}
		})
	})
	go func() { _ = n.Show() }() // waits for the user's permission at first
}

// isFolder is whether there is a folder at path.
func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// shortPath returns path with the home folder as "~".
func shortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+"/"); ok {
		return "~/" + rest
	}
	return path
}

// folderName returns the name of the folder at path, "~" for the home one.
func folderName(path string) string {
	if short := shortPath(path); short == "~" {
		return short
	}
	return filepath.Base(path)
}

// label makes the text of the name of a tab or a pane with its folder, as
// folder writes it, dimmed and lighter after it: "zsh ~".
func (w *window) label(name, dir func() string, folder func(path string) string) ui.Element {
	return ui.Spans(func() []ui.Span {
		spans := []ui.Span{{Text: name()}}
		if dir := dir(); dir != "" && w.prefs.Get().ShowFolder {
			spans = append(spans, ui.Span{Text: " " + folder(dir), Style: s.Of(s.FontWeight(s.Regular), s.TextColor(w.look().tertiary))})
		}
		return spans
	}).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20))
}
