package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// tab is a shell running in a terminal, one row of the sidebar.
//
// It is named after what runs in it: the shell, as "zsh", or the title a
// running program gave its terminal. The folder follows the name.
type tab struct {
	id    string
	term  *terminal.Terminal
	shell string
	// program is the title the running program set, "" for none.
	program *ui.Signal[string]
	// running is whether a command runs, as far as the shell tells: zsh does.
	running *ui.Signal[bool]
	// tool is the name of the program running in it, of those that Relay
	// knows, "" for none. tty is the device of its terminal, 0 until known,
	// which finds it.
	tool *ui.Signal[string]
	tty  int32
	// dir is the shell's folder.
	dir *ui.Signal[string]
	// custom is the name the user gave it, "" for none; renaming shows a
	// field in place of the name.
	custom   *ui.Signal[string]
	renaming *ui.Signal[bool]
	// pinned keeps it above the others of its group. Muted, it neither
	// rings nor notifies. unread marks that it did since it was seen.
	pinned, muted, unread *ui.Signal[bool]
	// branch is the Git branch of its folder, "" outside of repositories.
	branch *ui.Signal[string]
	// group is the group it is in. The window's tabs are set anew
	// as it changes, which the sidebar follows.
	group *group

	// The last title and when it came. A shell's prompt may set one, as
	// "user@host:~", and some set the command's just before it runs.
	title   string
	titleAt time.Time

	// zoom is the points its text is larger than the settings have it.
	zoom float32
}

// name is the name the user gave the tab, or what runs in it. An AI tool
// goes by its own name, whatever title it sets.
func (t *tab) name() string {
	if name := t.custom.Get(); name != "" {
		return name
	}
	tool := toolNamed(t.tool.Get())
	if tool != nil && isAI(tool.name) {
		return tool.shortName()
	}
	if p := t.program.Get(); p != "" {
		return p
	}
	if tool != nil {
		return tool.name
	}
	return t.shell
}

// titled takes a title that the terminal got.
func (t *tab) titled(title string) {
	if dev, ok := strings.CutPrefix(title, ttyTitle); ok {
		if n, err := strconv.ParseInt(dev, 10, 32); err == nil && t.tty == 0 {
			t.tty = int32(n)
		}
		return
	}
	t.title, t.titleAt = strings.TrimSpace(title), time.Now()
	// The title of a prompt says what the name and the folder do. Shells
	// that do not tell when commands run show every title.
	if t.term.ShellStatus().Phase != terminal.ShellIdle {
		t.program.Set(t.title)
	}
}

// phase takes what the shell does now.
func (t *tab) phase(p terminal.ShellPhase) {
	t.running.Set(p == terminal.ShellRunning)
	switch {
	case p == terminal.ShellIdle:
		t.program.Set("")
	case p == terminal.ShellRunning && time.Since(t.titleAt) < 150*time.Millisecond:
		t.program.Set(t.title)
	}
}

// zoomBy makes the tab's text n points larger, or as the settings have it
// for 0.
func (t *tab) zoomBy(n float32) {
	size := float32(current.FontSize)
	if n == 0 {
		t.zoom = 0
	} else {
		t.zoom = min(max(size+t.zoom+n, 8), 48) - size
	}
	t.term.SetFont(t.font(current))
}

// font is the font of v at the tab's zoom.
func (t *tab) font(v settings.Values) terminal.Font {
	f := font(v)
	f.Size = min(max(f.Size+t.zoom, 8), 48)
	return f
}

// newTab opens a tab after the others of g, or in a group of its own when
// nil, and shows it. In a project the shell starts in its folder. It runs
// on the main thread, in the window's view or its handlers.
func (w *window) newTab(g *group) {
	if g != nil && g.isProject() {
		dir := g.path
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			showError("Relay can’t find the project’s folder", fmt.Errorf("“%s” may have been moved or deleted. Remove the project from the sidebar, then add it again.", shortPath(dir)))
			return
		}
		w.newTabAt(g, dir)
		return
	}
	w.newTabAt(g, w.newTabFolder())
}

// newTabAt is newTab with the shell starting in dir.
func (w *window) newTabAt(g *group, dir string) {
	w.next++
	t := &tab{
		id: fmt.Sprint(w.next), group: g, shell: shellName(loginShell()),
		program: ui.NewSignal(""), running: ui.NewSignal(false), dir: ui.NewSignal(dir),
		tool:   ui.NewSignal(""),
		custom: ui.NewSignal(""), renaming: ui.NewSignal(false), branch: ui.NewSignal(""),
		pinned: ui.NewSignal(false), muted: ui.NewSignal(false), unread: ui.NewSignal(false),
	}
	if current.Shell != "" {
		t.shell = shellName(current.Shell)
	}
	o := terminalOptions(current)
	o.Dir = dir
	// The menu's commands, for the keys it does not get: ⌘= is ⌘+ too.
	o.OnKey = func(mods ui.Modifiers, key ui.Key) bool {
		if key == ui.KeyEqual && mods&^ui.Shift == ui.Super {
			t.zoomBy(1)
			return true
		}
		return false
	}
	// The callbacks run on a goroutine of the terminal.
	o.OnTitle = func(title string) { w.c.Post(func() { t.titled(title) }) }
	o.OnShellStatus = func(st terminal.ShellStatus) {
		w.c.Post(func() {
			t.phase(st.Phase)
			if st.Phase == terminal.ShellIdle { // the command may have changed them
				w.refreshBranch(t)
				w.refreshUsage()
			}
		})
	}
	o.OnDirChange = func(dir string) {
		w.c.Post(func() {
			t.dir.Set(dir)
			w.refreshBranch(t)
		})
	}
	o.OnBell = func() { w.c.Post(func() { w.bell(t) }) }
	o.OnNotify = func(title, body string) { w.c.Post(func() { w.notify(t, title, body) }) }
	o.OnExit = func(int) { w.c.Post(func() { w.closeTab(t.id) }) }
	term, err := terminal.New(o)
	if err != nil {
		showError("Relay can’t start "+t.shell, err)
		return
	}
	t.term = term
	if g == nil {
		t.group = w.addGroup(w.randomName(), "")
	}
	w.tabs.Set(append(slices.Clone(w.tabs.Peek()), t))
	t.group.open.Set(true)
	w.refreshBranch(t)
	w.selected.Set(t.id)
}

// newTabFolder is where the settings have new tabs start: the home folder
// when the one they name is gone.
func (w *window) newTabFolder() string {
	home, _ := os.UserHomeDir()
	dir := ""
	switch current.Folder {
	case settings.FolderCurrent:
		if t := w.find(w.selected.Peek()); t != nil {
			dir = t.dir.Peek()
		}
	case settings.FolderCustom:
		dir = current.CustomFolder
	}
	if info, err := os.Stat(dir); dir == "" || err != nil || !info.IsDir() {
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
	if !current.ConfirmClose || !t.running.Peek() {
		w.closeTab(id)
		return
	}
	w.confirm("Close this tab?", fmt.Sprintf("“%s” is still running. Closing the tab ends it.", t.name()), "Close Tab", func() { w.closeTab(id) })
}

// busy returns how many of the tabs have a command running.
func (w *window) busy() int {
	n := 0
	for _, t := range w.tabs.Peek() {
		if t.running.Peek() {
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
		return "A command is still running in 1 tab. " + what + " ends it."
	}
	return fmt.Sprintf("Commands are still running in %d tabs. %s ends them.", n, what)
}

// seen is whether the user looks at t.
func (w *window) seen(t *tab) bool { return w.win.IsFocused() && w.selected.Peek() == t.id }

// startRenaming shows a field in place of t's name in the sidebar.
func (w *window) startRenaming(t *tab) {
	w.sidebar.Set(true)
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

// notify shows a notification a program sent, unless the user is looking
// at its tab. A click on it shows the tab.
func (w *window) notify(t *tab, title, body string) {
	if t.muted.Peek() || w.seen(t) {
		return
	}
	t.unread.Set(true)
	if !current.Notifications {
		return
	}
	if title == "" {
		title = t.name()
	}
	n := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body, Group: t.id})
	n.OnClick(func() {
		w.win.Show()
		w.win.Focus()
		w.win.Update(func() {
			if w.find(t.id) != nil {
				w.selected.Set(t.id)
			}
		})
	})
	go func() { _ = n.Show() }() // waits for the user's permission at first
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

// label makes the text of a tab's name with its folder, as folder writes
// it, dimmed after it: "zsh ~".
func (w *window) label(t *tab, folder func(path string) string) ui.Element {
	return ui.Spans(func() []ui.Span {
		spans := []ui.Span{{Text: t.name()}}
		if dir := t.dir.Get(); dir != "" && w.prefs.Get().ShowFolder {
			spans = append(spans, ui.Span{Text: " " + folder(dir), Style: s.TextColor(w.look().tertiary)})
		}
		return spans
	}).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20))
}
