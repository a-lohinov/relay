package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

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

// newTab opens a tab after the others of g, or in the group of the tab shown
// when nil, and shows it. In a project the shell starts in its folder. It runs
// on the main thread, in the window's view or its handlers.
func (w *window) newTab(g *group) {
	if g == nil {
		g = w.shownGroup()
	}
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

// newSession opens a tab in a group of its own.
func (w *window) newSession() { w.newTabAt(nil, w.newTabFolder()) }

// shownGroup is the group of the tab shown, nil for none.
func (w *window) shownGroup() *group {
	if t := w.find(w.selected.Peek()); t != nil {
		return t.group
	}
	return nil
}

// newHomeTab opens a tab in the user's home folder, wherever the settings
// have the others start.
func (w *window) newHomeTab() {
	home, _ := os.UserHomeDir()
	w.newTabAt(w.shownGroup(), home)
}

// newTabAt is newTab with the shell starting in dir. It returns the tab, or
// nil when the shell can't start.
func (w *window) newTabAt(g *group, dir string) *tab {
	t := w.blankTab(g)
	p := w.newPane(t, dir)
	if p == nil {
		return nil
	}
	w.addTab(t, &layout{pane: p})
	return t
}

// addTab adds t with its panes after the others of its group, or in a group
// of its own when it has none, and shows it.
func (w *window) addTab(t *tab, l *layout) {
	t.layout, t.focus = ui.NewSignal(l), ui.NewSignal(l.panes()[0])
	if t.group == nil {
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
	detail := fmt.Sprintf("“%s” is still running. Closing the tab ends it.", busy[0].name())
	if len(busy) > 1 {
		detail = fmt.Sprintf("Commands are still running in %d panes. Closing the tab ends them.", len(busy))
	}
	w.confirm("Close this tab?", detail, "Close Tab", func() { w.closeTab(id) })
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
	w.ask(question{message: message, detail: detail, action: action, no: "Cancel"}, fn)
}

// question is what a confirmation asks. no is what the button that does
// nothing says, which Return presses too when unasked: the user may be
// typing as the question comes.
type question struct {
	message, detail, action, no string
	unasked                     bool
}

// ask asks q, and runs fn when the user chooses its action.
func (w *window) ask(q question, fn func()) {
	if w.asking {
		return
	}
	w.asking = true
	byReturn := 0
	if q.unasked {
		byReturn = 1
	}
	// The dialog blocks until it closes.
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageWarning, Message: q.message, Detail: q.detail,
			Buttons: []string{q.action, q.no}, CancelButton: 1, DefaultButton: byReturn,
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
		return "A command is still running in 1 tab. " + what + " ends it."
	}
	return fmt.Sprintf("Commands are still running in %d tabs. %s ends them.", n, what)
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

// away is whether the user does not look at p's tab, and wants to hear of it.
func (w *window) away(p *pane) bool { return !p.tab.muted.Peek() && !w.seen(p.tab) }

// notify shows a notification a program in p sent, unless the user is
// looking at its tab.
func (w *window) notify(p *pane, title, body string) {
	if !w.away(p) {
		return
	}
	if !current.Notifications {
		p.tab.unread.Set(true)
		return
	}
	if title == "" {
		title = p.name()
	}
	o := mygo.NotificationOptions{Title: title, Body: body}
	// Relay told of the same, maybe in fewer words: these take their place,
	// without another sound.
	if p.agentNote != nil {
		o.ID, o.Level = p.agentNote.ID(), mygo.NotificationPassive
	}
	w.tell(p, o)
}

// tell marks p's tab unread and shows a notification, a click on which shows
// the pane.
func (w *window) tell(p *pane, o mygo.NotificationOptions) *mygo.Notification {
	t := p.tab
	t.unread.Set(true)
	p.told = time.Now()
	o.Group = t.id
	n := mygo.NewNotification(o)
	if w.win == nil { // in tests
		return n
	}
	n.OnClick(p.reveal)
	go func() { _ = n.Show() }() // waits for the user's permission at first
	return n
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
