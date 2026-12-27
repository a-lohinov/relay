package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// longCommand is how long a command runs before its header tells the time.
	longCommand = 5 * time.Second
	// notifyAfter is how long one ran for its end to be worth a notification.
	notifyAfter = 10 * time.Second
	// statusRoom is the least width of a card whose header has the status.
	statusRoom = 320
)

// outcome is how a command ended.
type outcome uint8

const (
	// outcomeNone is of commands that nothing is to be said of.
	outcomeNone outcome = iota
	outcomeDone
	outcomeFailed
	// outcomeStopped is of those that the user interrupted.
	outcomeStopped
)

// result is what a pane's header says of its last command.
type result struct {
	outcome outcome
	code    int
	// took is how long it ran, 0 for one too short to tell.
	took time.Duration
	// command is what ran, "" when unknown.
	command string
}

// resultOf is how a command that ran for took ended, by what its shell says.
func resultOf(st terminal.ShellStatus, took time.Duration) result {
	r := result{outcome: outcomeDone, took: took.Truncate(time.Second)}
	if took < longCommand {
		r.took = 0
	}
	if st.HasExitCode {
		r.code = st.ExitCode
	}
	switch r.code {
	case 0, 128 + 13: // SIGPIPE: what read its output had enough
	case 128 + 2: // SIGINT
		r.outcome = outcomeStopped
	case 128 + 17, 128 + 18: // SIGSTOP and SIGTSTP: it is only suspended
		return result{}
	default:
		r.outcome = outcomeFailed
	}
	if r.took == 0 && r.outcome != outcomeFailed {
		return result{}
	}
	return r
}

// text is what the header shows of r, after its icon.
func (r result) text() string {
	var parts []string
	switch r.outcome {
	case outcomeFailed:
		parts = append(parts, fmt.Sprint("Exit ", r.code))
	case outcomeStopped:
		parts = append(parts, "Stopped")
	}
	if r.took > 0 {
		parts = append(parts, shortTime(r.took))
	}
	return strings.Join(parts, "  ")
}

// String says r in words, for tooltips and assistive technology.
func (r result) String() string {
	command := r.command
	if command == "" {
		command = "The last command"
	}
	after := ""
	if r.took > 0 {
		after = " after " + shortTime(r.took)
	}
	switch r.outcome {
	case outcomeDone:
		return command + " finished" + after
	case outcomeFailed:
		return fmt.Sprintf("%s failed with exit code %d%s", command, r.code, after)
	case outcomeStopped:
		return command + " was stopped" + after
	}
	return ""
}

// shortTime writes d with its two largest units, as "1m 24s".
func shortTime(d time.Duration) string {
	n := int(d / time.Second)
	switch {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 60*60:
		return fmt.Sprintf("%dm %ds", n/60, n%60)
	case n < 24*60*60:
		return fmt.Sprintf("%dh %dm", n/60/60, n/60%60)
	}
	return fmt.Sprintf("%dd %dh", n/24/60/60, n/60/60%24)
}

// began takes that a command started in p.
func (p *pane) began(at time.Time) {
	p.started, p.interactive, p.command = at, false, nil
	p.elapsed.Set(0)
	p.result.Set(result{})
}

// ticks shows how long p's command runs. One that takes the terminal over,
// as an editor or an agent, is there for as long as the user likes.
func (p *pane) ticks(now time.Time) {
	if p.started.IsZero() {
		return
	}
	tool := toolNamed(p.tool.Peek())
	if tool != nil && (tool.stays || isAI(tool.name)) || p.term.Viewport().Alt {
		p.interactive = true
	}
	d := now.Sub(p.started).Truncate(time.Second)
	if p.interactive || d < longCommand {
		d = 0
	}
	p.elapsed.Set(d)
}

// ended takes how p's command ended, and tells the user of a long one that
// they are not looking at.
func (w *window) ended(p *pane, st terminal.ShellStatus, at time.Time) {
	var took time.Duration
	if !p.started.IsZero() {
		took = at.Sub(p.started)
	}
	if p.pending == "" {
		p.talk.Set(talk{}) // the user left the agent, or it did not start
	}
	interactive, command := p.interactive, commandLabel(p.command)
	p.started, p.interactive = time.Time{}, false
	p.elapsed.Set(0)
	if interactive {
		p.result.Set(result{})
		return
	}
	r := resultOf(st, took)
	r.command = command
	if r.outcome == outcomeNone {
		r = result{}
	}
	p.result.Set(r)
	if took < notifyAfter || r.outcome != outcomeDone && r.outcome != outcomeFailed || !current.CommandNotifications || !w.away(p) || p.opener != "" {
		// What opened p waits for it.
		return
	}
	if command == "" {
		command = "Command"
	}
	title, body := command+" finished", "Took "+shortTime(r.took)
	if r.outcome == outcomeFailed {
		title, body = command+" failed", fmt.Sprintf("Exit code %d after %s", r.code, shortTime(r.took))
	}
	if dir := p.dir.Peek(); dir != "" {
		body += " in " + shortPath(dir)
	}
	w.tell(p, mygo.NotificationOptions{Title: title, Body: body})
}

// statusView makes what p's header says of its command: how long it runs, or
// how it ended.
func (w *window) statusView(p *pane) {
	said := func() string {
		if d := p.elapsed.Get(); d > 0 {
			return "Running for " + shortTime(d)
		}
		return p.result.Get().String()
	}
	icon := func() *ui.SVG {
		switch {
		case p.elapsed.Get() > 0:
			return clockIcon
		case p.result.Get().outcome == outcomeDone:
			return checkIcon
		}
		return failedIcon
	}
	row := ui.Row().Label(said).Style(s.Gap(4), s.Margin(0, 8, 0, 12), s.Align(s.Center), s.NoShrink(true), s.Dynamic(func() s.Attr {
		if p.elapsed.Get() == 0 && p.result.Get().outcome == outcomeFailed {
			return s.TextColor(colorFailed)
		}
		return s.TextColor(w.look().tertiary)
	})).Children(func() {
		ui.Icon(icon).Style(icon16, s.NoShrink(true))
		ui.Text(func() string {
			if d := p.elapsed.Get(); d > 0 {
				return shortTime(d)
			}
			return p.result.Get().text()
		}).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.FontFeatures("tnum"))
	})
	w.hint(row, said)
}

// commandLine is the command that made the process of data (see programs),
// as the user typed it as far as can be told: its program by its name, and a
// script without the interpreter that its first line names.
func commandLine(data []byte) []string {
	_, args := procArgs(data)
	for len(args) > 0 && args[len(args)-1] == "" {
		args = args[:len(args)-1]
	}
	if len(args) == 1 {
		args = strings.Fields(args[0]) // a title, as "npm run dev"
	}
	if len(args) == 0 {
		return nil
	}
	args = append([]string(nil), args...)
	if len(args) > 1 && isInterpreter(filepath.Base(args[0])) {
		// Of a script on the PATH, the system gives the whole path. One
		// the user names after the interpreter is mostly not absolute.
		if script := args[1]; filepath.IsAbs(script) || filepath.IsAbs(args[0]) && strings.Contains(script, "/") {
			args = args[1:]
		}
	}
	if filepath.IsAbs(args[0]) {
		args[0] = filepath.Base(args[0])
	}
	return args
}

// commandLabel names a command: its program and up to two words after it, as
// "go test ./...", without its flags and what follows them, which may hold
// secrets.
func commandLabel(args []string) string {
	n := 0
	for n < min(len(args), 3) && (n == 0 || !strings.HasPrefix(args[n], "-") && !strings.ContainsAny(args[n], "=@")) {
		n++
	}
	label := []rune(strings.Join(args[:n], " "))
	if len(label) > 48 {
		return string(label[:47]) + "…"
	}
	return string(label)
}
