package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"

	"relay/modules/settings"
)

// serve has the windows of the test keep their shells in a server of its own,
// run in this process, whose folder is short enough for a socket's path.
func serve(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "relay-")
	if err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	ended := make(chan error, 1)
	started, was := false, startServer
	keep = true
	startServer = func() error {
		started = true
		go func() { ended <- runServer(dir) }()
		return nil
	}
	t.Cleanup(func() {
		stopServer()
		keep, startServer = false, was
		if started {
			select {
			case err := <-ended:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(20 * time.Second):
				t.Error("the server does not end")
			}
		}
		_ = os.RemoveAll(dir)
	})
}

// leave closes o as Relay's quitting does, and returns what comes back.
func (o *opened) leave() savedWindow {
	state := o.saved()
	for _, t := range o.tabs.Peek() {
		for _, p := range t.panes() {
			p.leave()
		}
	}
	return state
}

func TestServerKeepsShells(t *testing.T) {
	serve(t)
	o := open(t, nil)
	p := o.tabs.Peek()[0].focus.Peek()
	if p.link == nil {
		t.Fatal("the shell is not the server's")
	}
	o.says(p, "héllo-one")
	o.splitPane(p, true)
	second := o.tabs.Peek()[0].focus.Peek()
	o.says(second, "two")
	o.until("the sizes", func() bool { a, _ := p.term.Size(); b, _ := second.term.Size(); return a > 80 && a == b })
	p.term.Send([]byte("sleep 1; echo went-$((40+2)); cd /usr/lib\r"))
	time.Sleep(200 * time.Millisecond)
	state := o.leave()

	again := open(t, &state)
	tabs := again.tabs.Peek()
	if len(tabs) != 1 || len(tabs[0].panes()) != 2 {
		t.Fatalf("came back as %d tabs", len(tabs))
	}
	first := tabs[0].panes()[0]
	if first.key != p.key {
		t.Error("the shell is another one")
	}
	again.until("what ran on", func() bool { return strings.Contains(first.term.Text(), "went-42") })
	if text := first.term.Text(); !strings.Contains(text, "héllo-one") {
		t.Errorf("the terminal shows %q", text)
	}
	again.says(first, "three")

	first.term.Send([]byte("exit\r"))
	again.until("the end of the shell", func() bool { return len(tabs[0].panes()) == 1 })
	left := tabs[0].panes()[0]
	again.closePane(left)
	again.until("no shell", func() bool {
		conn, _, a, err := callServer(request{Do: "list"}, false)
		if err != nil {
			return false
		}
		conn.Close()
		return len(a.Shells) == 0
	})
}

// zsh has the windows of the test run zsh without the user's own files.
func zsh(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("PS1='%# '\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZDOTDIR", home)
}

func TestServerTellsStatus(t *testing.T) {
	serve(t)
	zsh(t)
	o := open(t, nil)
	current.Shell = "/bin/zsh"
	o.newTab(nil)
	p := o.tabs.Peek()[1].focus.Peek()
	o.until("a prompt", p.idle)
	if p.tty == 0 {
		t.Error("the terminal's device is unknown")
	}
	p.term.Send([]byte("cd /usr/lib && sleep 0.3 && printf 'a\\nb\\n' && false\r"))
	o.until("the command", p.running.Peek)
	o.until("its end", func() bool { return !p.running.Peek() && p.hasExit })
	if p.exit != 1 || p.dir.Peek() != "/usr/lib" {
		t.Errorf("exit %d in %q", p.exit, p.dir.Peek())
	}
	o.until("its output", func() bool { return p.output() == "a\nb" })

	// A command goes on, with how long it runs, and the title it gave.
	p.term.Send([]byte("printf '\\e]2;busy\\a'; sleep 30\r"))
	o.until("the title", func() bool { return p.program.Peek() == "busy" })
	started := p.started
	state := o.leave()
	again := open(t, &state)
	q := again.tabs.Peek()[1].focus.Peek()
	again.until("the running command", func() bool { return q.running.Peek() && q.program.Peek() == "busy" })
	if d := q.started.Sub(started).Abs(); d > 200*time.Millisecond {
		t.Errorf("the command began %v apart", d)
	}
	q.term.Send([]byte("\x03"))
	again.until("the prompt", q.idle)
	q.clear()
	again.until("a clear screen", func() bool { return !strings.Contains(q.term.Text(), "sleep") })
}

// A pane whose server is lost gets a new shell in the same folder.
func TestServerLost(t *testing.T) {
	serve(t)
	o := open(t, nil)
	p := o.tabs.Peek()[0].focus.Peek()
	o.says(p, "one")
	p.link.conn.Close()
	o.until("another shell", func() bool { return o.tabs.Peek()[0].focus.Peek() != p })
	o.says(o.tabs.Peek()[0].focus.Peek(), "two")
}

func TestThemeByWire(t *testing.T) {
	light, _ := themes(settings.Values{})
	got := themeOf(colorsOf(light))
	if a, b := colorsOf(light), colorsOf(got); strings.Join(a, " ") != strings.Join(b, " ") {
		t.Errorf("got %v, want %v", b, a)
	}
	var none terminal.Theme
	if got := themeOf(colorsOf(&none)); colorsOf(got)[0] != "" {
		t.Error("no color came as one")
	}
}

// ask runs the relay command of args as from a pane, and returns its output and
// its code once done.
func (o *opened) ask(from *pane, args ...string) (string, int) {
	o.t.Helper()
	var out, bad bytes.Buffer
	o.t.Setenv(paneVariable, from.key)
	code := make(chan int, 1)
	go func() { code <- runCommand(args, &out, &bad) }()
	got := -1
	o.until("the command "+strings.Join(args, " "), func() bool {
		select {
		case got = <-code:
			return true
		default:
			return false
		}
	})
	return strings.TrimSpace(out.String() + bad.String()), got
}

// control has the relay command of the test find o.
func (o *opened) control() {
	o.t.Helper()
	dir, err := os.MkdirTemp("/tmp", "relay-")
	if err != nil {
		o.t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, controlSocket))
	if err != nil {
		o.t.Fatal(err)
	}
	o.t.Setenv(socketVariable, l.Addr().String())
	main, all := onMain, orderWindows
	onMain = func(fn func()) {
		done := make(chan struct{})
		o.c.Post(func() { fn(); close(done) })
		<-done
	}
	orderWindows = func() []*window { return []*window{o.window} }
	go takeOrders(l)
	o.t.Cleanup(func() {
		l.Close()
		onMain, orderWindows = main, all
		_ = os.RemoveAll(dir)
	})
}

func TestAgentsCommands(t *testing.T) {
	zsh(t)
	o := open(t, nil)
	o.control()
	own := o.tabs.Peek()[0].focus.Peek()
	id, code := o.ask(own, "run", "--cwd", "/usr/lib", "--", "sh", "-c", "pwd; echo it fails; exit 3")
	if code != 0 || len(id) != 8 {
		t.Fatalf("run said %q (%d)", id, code)
	}
	if panes := o.tabs.Peek()[0].panes(); len(panes) != 2 || o.tabs.Peek()[0].focus.Peek() != own {
		t.Error("the pane is not beside, or took the focus")
	}
	if out, code := o.ask(own, "wait", id); code != 3 {
		t.Errorf("wait said %q (%d)", out, code)
	}
	if out, _ := o.ask(own, "read", id); out != "/usr/lib\nit fails" {
		t.Errorf("read gave %q", out)
	}
	if out, code := o.ask(own, "run", "--pane", id, "sleep 30"); code != 0 || out != id {
		t.Errorf("run again said %q (%d)", out, code)
	}
	if out, code := o.ask(own, "run", "--pane", id, "true"); code != 1 {
		t.Errorf("run in a busy pane said %q (%d)", out, code)
	}
	if out, code := o.ask(own, "wait", id, "--timeout", "0.5"); code != 124 {
		t.Errorf("a wait too short said %q (%d)", out, code)
	}
	o.ask(own, "send", id, "--key", "ctrl-c")
	if out, code := o.ask(own, "wait", id); code != 130 {
		t.Errorf("after ctrl-c wait said %q (%d)", out, code)
	}
	o.ask(own, "send", id, "echo typed", "--enter")
	if out, code := o.ask(own, "wait", id); code != 0 {
		t.Errorf("after send wait said %q (%d)", out, code)
	}
	if out, _ := o.ask(own, "read", id); out != "typed" {
		t.Errorf("read gave %q", out)
	}

	// The user's panes are not the agent's, nor is its own.
	o.newTab(nil)
	users := o.tabs.Peek()[1].focus.Peek()
	for _, args := range [][]string{{"read", users.handle()}, {"send", users.handle(), "x"}, {"close", users.handle()}, {"send", own.handle(), "x"}} {
		if out, code := o.ask(own, args...); code != 1 {
			t.Errorf("%v said %q (%d)", args, out, code)
		}
	}
	if _, code := o.ask(users, "read", id); code != 1 {
		t.Error("another pane reads it")
	}
	current.AgentControl = settings.AgentControlAll
	if out, code := o.ask(own, "read", users.handle()); code != 0 {
		t.Errorf("with all allowed, read said %q (%d)", out, code)
	}
	if _, code := o.ask(own, "close", users.handle()); code != 1 {
		t.Error("it closed the user's pane")
	}
	current.AgentControl = settings.AgentControlNone
	if _, code := o.ask(own, "read", id); code != 1 {
		t.Error("it reads while turned off")
	}
	current.AgentControl = settings.AgentControlOwn
	if _, code := o.ask(own, "close", id); code != 0 || len(o.tabs.Peek()[0].panes()) != 1 {
		t.Error("the pane stays open")
	}
	if out, code := o.ask(&pane{key: "x"}, "run", "true"); code != 1 {
		t.Errorf("a stranger's run said %q (%d)", out, code)
	}
}

func TestParseOrder(t *testing.T) {
	for _, c := range []struct{ args, do, command, text string }{
		{"run|go|test|./...", "run", "go test ./...", ""},
		{"run|--down|--|echo|a b", "run", "echo 'a b'", ""},
		{"run|make && ./run", "run", "make && ./run", ""},
		{"run|ls|--right", "run", "ls --right", ""},
		{"send|1|yes|--enter", "send", "", "yes"},
		{"send|1|--|-x", "send", "", "-x"},
	} {
		o, _, err := parseOrder(strings.Split(c.args, "|"))
		if err != nil || o.Do != c.do || o.Command != c.command || o.Text != c.text {
			t.Errorf("%s: %+v, %v", c.args, o, err)
		}
	}
	for _, args := range []string{"", "run", "wait", "wait|1|--timeout", "wait|1|--timeout|x", "read|1|2", "send|1", "dance|1", "run|--loud|x"} {
		if o, _, err := parseOrder(strings.FieldsFunc(args, func(r rune) bool { return r == '|' })); err == nil {
			t.Errorf("%q is taken: %+v", args, o)
		}
	}
	if _, err := keysOf([]string{"ctrl-c", "enter"}); err != nil {
		t.Error(err)
	}
	if _, err := keysOf([]string{"f13"}); err == nil {
		t.Error("f13 is a key")
	}
}
