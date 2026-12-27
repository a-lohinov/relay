package main

import (
	"bufio"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// What runs in a pane, an agent above all, can open panes beside it, run
// commands there, wait for them, read what they print and type to them: with
// the relay command, which asks Relay at a socket. It says which pane it is in
// by the key that the pane's shell got (see paneEnvironment), and controls the
// panes that were opened from there, unless the settings let it control all.
// That keeps agents from what is not theirs by mistake. It is no wall between
// programs of the same user.

const (
	// commandFlag starts Relay's program as the relay command.
	commandFlag   = "--pane-command"
	controlSocket = "control.sock"
	// The variables of a pane's shell.
	paneVariable    = "RELAY_PANE"
	socketVariable  = "RELAY_SOCKET"
	programVariable = "RELAY_BIN"
)

// paneEnvironment is what the shell of the pane of key gets, for the relay
// command there: it is at the end of the PATH, after the user's own.
func paneEnvironment(key string) []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	dir := serverDir()
	return []string{
		paneVariable + "=" + key, socketVariable + "=" + filepath.Join(dir, controlSocket), programVariable + "=" + exe,
		"PATH=" + os.Getenv("PATH") + ":" + filepath.Join(dir, "bin"),
	}
}

// order is what the command asks of Relay.
type order struct {
	Do string `json:"do"`
	// From is the key of the pane it runs in, and Pane the name of the one
	// that it is about.
	From string `json:"from"`
	Pane string `json:"pane,omitempty"`
	// Dir and Command are what to run and where, Where "right", "down" or
	// "tab", or "" for Relay to choose.
	Dir     string `json:"dir,omitempty"`
	Command string `json:"command,omitempty"`
	Where   string `json:"where,omitempty"`
	// Text and Keys are what to type.
	Text string   `json:"text,omitempty"`
	Keys []string `json:"keys,omitempty"`
	// Wait is how long to wait at most.
	Wait time.Duration `json:"wait,omitempty"`
	// Screen is whether to read what the screen shows.
	Screen bool `json:"screen,omitempty"`
}

// reply is what Relay answers.
type reply struct {
	Error string `json:"error,omitempty"`
	Pane  string `json:"pane,omitempty"`
	Text  string `json:"text,omitempty"`
	// Running is whether a command does still. Exit is how the last one ended,
	// nil when the shell does not tell.
	Running bool `json:"running,omitempty"`
	Exit    *int `json:"exit,omitempty"`
}

// handle is the name of p for the command: the key is for its shell alone.
func (p *pane) handle() string {
	sum := sha256.Sum256([]byte(p.key))
	return hex.EncodeToString(sum[:4])
}

// startControl takes the orders of the relay command, and puts that where the
// panes' shells find it.
func startControl() {
	dir := serverDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		log.Print(err)
		return
	}
	refreshCommand(filepath.Join(bin, commandName()), true)
	go func() {
		// The one that the user installed may be of an earlier version.
		for _, in := range filepath.SplitList(shellPath()) {
			if at := filepath.Join(in, commandName()); isCommand(at) {
				refreshCommand(at, false)
			}
		}
	}()
	if current.AgentSkill {
		if err := teachAgents(true); err != nil {
			log.Print(err)
		}
	}
	l, err := listenAt(filepath.Join(dir, controlSocket))
	if err != nil {
		log.Print("the relay command: ", err)
		return
	}
	go takeOrders(l)
}

// refreshCommand writes the command to at when what is there is another.
func refreshCommand(at string, make bool) {
	have, err := os.ReadFile(at)
	if err == nil && string(have) == string(commandFile()) || err != nil && !make {
		return
	}
	if err := writeCommand(at, commandFile()); err != nil && make {
		log.Print(err)
	}
}

func takeOrders(l net.Listener) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			var o order
			in := bufio.NewReader(conn)
			line, err := in.ReadBytes('\n')
			if err != nil || json.Unmarshal(line, &o) != nil {
				return
			}
			// The command that waits may be interrupted.
			gone := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, in)
				close(gone)
			}()
			r, err := obey(o, gone)
			if err != nil {
				r = reply{Error: err.Error()}
			}
			_ = json.NewEncoder(conn).Encode(r)
		}()
	}
}

// onMain runs fn on the main thread and waits for it. Tests have their own.
var onMain = func(fn func()) { mygo.RunOnMain(fn) }

// orderWindows are the windows whose panes the command finds.
var orderWindows = func() []*window { return allWindows(nil) }

// paneWhere returns the open pane that is says yes to, nil for none.
func paneWhere(is func(p *pane) bool) *pane {
	for _, w := range orderWindows() {
		for _, t := range w.tabs.Peek() {
			for _, p := range t.panes() {
				if is(p) {
					return p
				}
			}
		}
	}
	return nil
}

// openedBy is whether p was opened from the pane of key, or from one that was.
func (p *pane) openedBy(key string) bool {
	seen := map[string]bool{}
	for up := p.opener; up != "" && !seen[up]; {
		if up == key {
			return true
		}
		seen[up] = true
		parent := paneWhere(func(o *pane) bool { return o.key == up })
		if parent == nil {
			return false
		}
		up = parent.opener
	}
	return false
}

// obey does what o says.
func obey(o order, gone <-chan struct{}) (reply, error) {
	var p *pane
	var r reply
	var err error
	onMain(func() {
		from := paneWhere(func(p *pane) bool { return p.key == o.From && o.From != "" })
		switch {
		case from == nil:
			err = errors.New("this works in a pane of Relay that is open")
			return
		case current.AgentControl == settings.AgentControlNone:
			err = errors.New("the user turned this off, in Relay’s Settings under AI Tools")
			return
		case o.Do == "run" && o.Pane == "":
			p, err = from.owner.openFor(from, o)
		default:
			p = paneWhere(func(p *pane) bool { return p.handle() == o.Pane })
			switch {
			case p == nil:
				err = fmt.Errorf("there is no pane %s: it may have been closed", o.Pane)
			case p == from:
				err = errors.New("that is the pane this runs in")
			case !p.openedBy(from.key) && (o.Do == "close" || current.AgentControl != settings.AgentControlAll):
				err = fmt.Errorf("pane %s was not opened from here, and the user lets this control only panes that were", o.Pane)
			}
		}
		if err == nil {
			r, err = p.owner.order(p, o)
		}
	})
	if err != nil || o.Do != "wait" {
		return r, err
	}
	return p.waited(o.Wait, gone)
}

// order does what o says to p, but for waiting. Main thread.
func (w *window) order(p *pane, o order) (reply, error) {
	r := reply{Pane: p.handle()}
	switch o.Do {
	case "run":
		if o.Command == "" {
			return r, nil
		}
		if err := typeable(o.Command); err != nil {
			return r, err
		}
		if p.busyNow() {
			return r, fmt.Errorf("a command still runs in pane %s", r.Pane)
		}
		p.hasExit = false
		if o.Pane == "" {
			w.run(p, o.Command) // its shell is about to start
		} else {
			p.types([]byte(o.Command + "\r"))
		}
	case "send":
		keys, err := keysOf(o.Keys)
		if err != nil {
			return r, err
		}
		if o.Text != "" {
			p.term.Send([]byte(o.Text))
		}
		if len(keys) > 0 {
			send := func() {
				if slices.Contains(o.Keys, "enter") && !p.running.Peek() {
					p.types(keys)
				} else {
					p.term.Send(keys)
				}
			}
			if o.Text == "" {
				send()
			} else {
				// Apart from the text: programs take what comes at once as
				// pasted, with Return a part of it.
				time.AfterFunc(60*time.Millisecond, func() { onMain(send) })
				p.sent = time.Now()
			}
		}
	case "read":
		if r.Running = p.busyNow(); !o.Screen {
			r.Text = p.output()
		}
		if r.Text == "" {
			r.Text = strings.TrimRight(p.term.Text(), " \n")
		}
	case "close":
		w.closePane(p)
	case "wait":
	default:
		return r, errors.New("Relay does not know this command")
	}
	return r, nil
}

// types sends p's shell a line, which it is to run.
func (p *pane) types(line []byte) {
	p.sent = time.Now()
	p.term.Send(line)
}

// startsWithin is how soon after a line was typed its command starts. A shell
// that then says nothing had none to run.
const startsWithin = 1500 * time.Millisecond

// busyNow is whether a command runs in p, or is about to.
func (p *pane) busyNow() bool {
	return p.pending != "" || p.running.Peek() || !p.sent.IsZero() && time.Since(p.sent) < startsWithin
}

// said wakes who waits for p, whose shell does something else now.
func (p *pane) said(now terminal.ShellPhase) {
	if now == terminal.ShellRunning || p.hasExit {
		p.sent = time.Time{}
	}
	for _, c := range p.waiters {
		close(c)
	}
	p.waiters = nil
}

// waited waits until no command runs in p, for as long as most.
func (p *pane) waited(most time.Duration, gone <-chan struct{}) (reply, error) {
	end := time.After(most)
	var change chan struct{}
	for {
		r := reply{}
		open := true
		onMain(func() {
			if open = !p.owner.closed && p.owner.has(p); !open {
				return
			}
			r.Pane, r.Running = p.handle(), p.busyNow()
			if !r.Running && p.hasExit {
				code := p.exit
				r.Exit = &code
			}
			if change == nil {
				change = make(chan struct{})
				p.waiters = append(p.waiters, change)
			}
		})
		if !open {
			return r, errors.New("the pane was closed")
		}
		if !r.Running {
			return r, nil
		}
		select {
		case <-change:
			change = nil
		case <-time.After(startsWithin / 2): // for what no shell tells
		case <-end:
			return r, nil
		case <-gone:
			return r, nil
		}
	}
}

// openFor opens a pane for what runs in from, which keeps the focus: beside
// it, or under the last one that it opened there. Where the room is short, or
// the user is in the midst of something that the change would disturb, it opens
// in a tab of its own.
func (w *window) openFor(from *pane, o order) (*pane, error) {
	if o.Command != "" {
		if err := typeable(o.Command); err != nil {
			return nil, err
		}
	}
	dir := o.Dir
	if dir == "" {
		dir = w.folderOf(from)
	} else if !isFolder(dir) {
		return nil, fmt.Errorf("there is no folder at %s", dir)
	}
	st := start{dir: dir, opener: from.key, zsh: true}
	beside, vertical := from, o.Where == "down"
	if o.Where == "" {
		all := from.tab.panes()
		if i := slices.IndexFunc(all, func(p *pane) bool { return p.opener == from.key }); i >= 0 {
			for _, p := range all {
				if p.opener == from.key {
					beside, vertical = p, true
				}
			}
		} else if !w.fits(from, false) {
			vertical = true
		}
	}
	shown := w.selected.Peek() == from.tab.id
	typing := w.palette.Peek() || w.drafting.Peek() || w.overview.Peek() || w.making.Peek() != "" || w.renames() ||
		from.tab.focus.Peek().find.open.Peek()
	if o.Where == "tab" || !w.fits(beside, vertical) || shown && typing {
		t := w.blankTab(from.tab.group)
		p := w.startPane(t, st)
		if p == nil {
			return nil, errors.New("Relay can’t start a shell")
		}
		t.layout, t.focus = ui.NewSignal(&layout{pane: p}), ui.NewSignal(p)
		tabs := slices.Clone(w.tabs.Peek())
		w.tabs.Set(slices.Insert(tabs, slices.Index(tabs, from.tab)+1, t))
		return p, nil
	}
	p := w.startPane(from.tab, st)
	if p == nil {
		return nil, errors.New("Relay can’t start a shell")
	}
	w.putBeside(beside, p, vertical)
	return p, nil
}

// renames is whether the user types a name in the sidebar.
func (w *window) renames() bool {
	return slices.ContainsFunc(w.tabs.Peek(), func(t *tab) bool { return t.renaming.Peek() }) ||
		slices.ContainsFunc(w.groups.Peek(), func(g *group) bool { return g.renaming.Peek() })
}

// typeable is nil for a command that the shell gets whole as it is typed.
func typeable(command string) error {
	if strings.ContainsFunc(command, unicode.IsControl) {
		return errors.New("the command must be a single line without tabs: put a longer one into a script")
	}
	return nil
}

// sentKeys are the keys that can be sent, by their names. Those with Control
// are "ctrl-a" to "ctrl-z".
var sentKeys = map[string]string{
	"enter": "\r", "tab": "\t", "esc": "\x1b", "space": " ", "backspace": "\x7f",
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
}

// keysOf is what the keys of names type.
func keysOf(names []string) ([]byte, error) {
	var out []byte
	for _, name := range names {
		letter, ctrl := strings.CutPrefix(name, "ctrl-")
		switch {
		case sentKeys[name] != "":
			out = append(out, sentKeys[name]...)
		case ctrl && len(letter) == 1 && letter[0] >= 'a' && letter[0] <= 'z':
			out = append(out, letter[0]-'a'+1)
		default:
			return nil, fmt.Errorf("there is no key %q: use enter, tab, esc, space, backspace, up, down, left, right, or ctrl-c", name)
		}
	}
	return out, nil
}

//go:embed shell/skill.md
var skillText string

// skillFile is the skill that has agents use the command.
func skillFile() string {
	return strings.NewReplacer("@APP@", mygo.App.Name(), "@NAME@", commandName()).Replace(skillText)
}

// skillFolders are where Claude Code and Codex look for the skill.
func skillFolders() []string {
	home, _ := os.UserHomeDir()
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if !filepath.IsAbs(claude) {
		claude = filepath.Join(home, ".claude")
	}
	return []string{filepath.Join(claude, "skills", commandName()), filepath.Join(home, ".agents", "skills", commandName())}
}

// teachAgents puts the skill where the agents find it, or takes it away. One of
// the same name that is not Relay's stays.
func teachAgents(on bool) error {
	for _, dir := range skillFolders() {
		at := filepath.Join(dir, "SKILL.md")
		have, err := os.ReadFile(at)
		ours := err == nil && strings.Contains(string(have), "Installed by "+mygo.App.Name()+".")
		switch {
		case err == nil && !ours:
			if on {
				return fmt.Errorf("Another skill is at %s.", shortPath(at))
			}
		case on && string(have) != skillFile():
			if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(at, []byte(skillFile()), 0o644)); err != nil {
				return err
			}
		case !on && ours:
			if err := os.Remove(at); err != nil {
				return err
			}
			_ = os.Remove(dir) // unless something else is there
		}
	}
	return nil
}

const commandUsage = `Usage: @NAME@ run [--right | --down | --tab] [--cwd folder] [--pane id] command...
       @NAME@ wait id [--timeout seconds]
       @NAME@ read id [--lines n] [--screen]
       @NAME@ send id [text] [--enter] [--key name]...
       @NAME@ close id
       @NAME@ skill`

// runCommand is the relay command of args in a pane. It returns the code to
// exit with.
func runCommand(args []string, out, bad io.Writer) int {
	name := strings.NewReplacer("@NAME@", filepath.Base(cmdOr(os.Getenv("RELAY_NAME"), "relay")))
	fail := func(err error) int {
		fmt.Fprintln(bad, name.Replace("@NAME@: ")+err.Error())
		return 1
	}
	o, lines, err := parseOrder(args)
	if err != nil {
		fmt.Fprintln(bad, name.Replace("@NAME@: ")+err.Error()+"\n\n"+name.Replace(commandUsage))
		return 2
	}
	if o.Do == "run" && o.Pane == "" && o.Dir == "" {
		o.Dir, _ = os.Getwd()
	}
	if o.Dir != "" {
		o.Dir, _ = filepath.Abs(o.Dir)
	}
	o.From = os.Getenv(paneVariable)
	conn, err := net.Dial("unix", os.Getenv(socketVariable))
	if err != nil {
		return fail(errors.New("Relay does not answer. If you run in a sandbox, it must allow a connection to " + os.Getenv(socketVariable)))
	}
	defer conn.Close()
	var r reply
	if json.NewEncoder(conn).Encode(o) != nil || json.NewDecoder(conn).Decode(&r) != nil {
		return fail(errors.New("Relay quit"))
	}
	if r.Error != "" {
		return fail(errors.New(r.Error))
	}
	switch o.Do {
	case "run":
		fmt.Fprintln(out, r.Pane)
	case "read":
		text := strings.Split(r.Text, "\n")
		if len(text) > lines {
			fmt.Fprintf(out, "[%d earlier lines left out: read more with --lines]\n", len(text)-lines)
			text = text[len(text)-lines:]
		}
		fmt.Fprintln(out, strings.Join(text, "\n"))
		if r.Running {
			fmt.Fprintln(bad, "[a command still runs]")
		}
	case "wait":
		switch {
		case r.Running:
			fmt.Fprintf(out, "Still running after %s. Wait again, or read what it printed so far.\n", shortTime(o.Wait))
			return 124
		case r.Exit == nil:
			fmt.Fprintln(out, "No command runs there.")
		default:
			fmt.Fprintf(out, "Ended with exit code %d.\n", *r.Exit)
			return *r.Exit
		}
	}
	return 0
}

func cmdOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// parseOrder reads the arguments of the command, and how many lines it is to
// print.
func parseOrder(args []string) (o order, lines int, err error) {
	o.Wait, lines = 100*time.Second, 200
	if len(args) == 0 {
		return o, lines, errors.New("say what to do")
	}
	o.Do, args = args[0], args[1:]
	if o.Do != "run" {
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return o, lines, errors.New("name the pane by the id that run printed")
		}
		o.Pane, args = args[0], args[1:]
	}
	value := func(i *int) (string, error) {
		if *i++; *i >= len(args) {
			return "", fmt.Errorf("%s needs a value", args[*i-1])
		}
		return args[*i], nil
	}
	var rest []string
	for i := 0; i < len(args); i++ {
		var v string
		var n float64
		arg := args[i]
		switch {
		case arg == "--":
			rest = append(rest, args[i+1:]...)
			i = len(args)
		case o.Do == "run" && (arg == "--right" || arg == "--down" || arg == "--tab"):
			o.Where = arg[2:]
		case o.Do == "run" && arg == "--cwd":
			o.Dir, err = value(&i)
		case o.Do == "run" && arg == "--pane":
			o.Pane, err = value(&i)
		case o.Do == "wait" && arg == "--timeout":
			if v, err = value(&i); err == nil {
				if n, err = strconv.ParseFloat(v, 64); err != nil || n <= 0 || n > 24*60*60 {
					err = errors.New("--timeout is in seconds")
				}
				o.Wait = time.Duration(n * float64(time.Second))
			}
		case o.Do == "read" && arg == "--lines":
			if v, err = value(&i); err == nil {
				if lines, err = strconv.Atoi(v); err != nil || lines <= 0 {
					err = errors.New("--lines is a number")
				}
			}
		case o.Do == "read" && arg == "--screen":
			o.Screen = true
		case o.Do == "send" && arg == "--enter":
			o.Keys = append(o.Keys, "enter")
		case o.Do == "send" && arg == "--key":
			v, err = value(&i)
			o.Keys = append(o.Keys, strings.ToLower(v))
		case strings.HasPrefix(arg, "-") && len(rest) == 0:
			err = fmt.Errorf("there is no option %s", arg)
		case o.Do == "run": // the command's own options follow it
			rest = append(rest, args[i:]...)
			i = len(args)
		default:
			rest = append(rest, arg)
		}
		if err != nil {
			return o, lines, err
		}
	}
	switch o.Do {
	case "run":
		// One argument is a line for the shell, as "make && ./run".
		if o.Command = quoted(rest); len(rest) == 1 {
			o.Command = rest[0]
		}
		if strings.TrimSpace(o.Command) == "" {
			err = errors.New("say what to run")
		}
	case "send":
		if o.Text = strings.Join(rest, " "); o.Text == "" && len(o.Keys) == 0 {
			err = errors.New("say what to send")
		}
	case "wait", "read", "close":
		if len(rest) > 0 {
			err = fmt.Errorf("%q is one too many", rest[0])
		}
	default:
		err = fmt.Errorf("there is no command %q", o.Do)
	}
	return o, lines, err
}

// openedView marks the header of a pane that a program opened, for the user to
// tell it from their own.
func (w *window) openedView(p *pane) {
	if p.opener == "" {
		return
	}
	name := func() string {
		if from := paneWhere(func(o *pane) bool { return o.key == p.opener }); from != nil {
			return "Opened by " + from.name()
		}
		return "Opened by an agent"
	}
	mark := ui.Row().Label(name).Style(s.Margin(0, 0, 0, 8), s.Align(s.Center), s.NoShrink(true), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).Children(func() {
		stillIcon(openedIcon)
	})
	w.hint(mark, name)
}
