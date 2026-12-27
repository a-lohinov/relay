package main

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/terminal"
)

func TestResultOf(t *testing.T) {
	for _, c := range []struct {
		code int
		took time.Duration
		text string
	}{
		{0, time.Second, ""},
		{0, 84 * time.Second, "1m 24s"},
		{1, time.Second, "Exit 1"},
		{2, 3*time.Hour + 5*time.Minute, "Exit 2  3h 5m"},
		{130, time.Second, ""},
		{130, 6 * time.Second, "Stopped  6s"},
		{141, time.Second, ""},
		{146, time.Minute, ""},
	} {
		if got := resultOf(terminal.ShellStatus{ExitCode: c.code, HasExitCode: true}, c.took).text(); got != c.text {
			t.Errorf("%d after %v is %q, not %q", c.code, c.took, got, c.text)
		}
	}
	if got := shortTime(26 * time.Hour); got != "1d 2h" {
		t.Errorf("26 hours are %q", got)
	}
}

func TestCommandLine(t *testing.T) {
	for _, c := range []struct {
		args  []string
		label string
	}{
		{[]string{"go", "test", "./...", "-count=1"}, "go test ./..."},
		{[]string{"/usr/bin/make", "all"}, "make all"},
		{[]string{"/bin/sh", "/opt/homebrew/bin/build", "all"}, "build all"},
		{[]string{"node", "server.js"}, "node server.js"},
		{[]string{"npm run dev", "", ""}, "npm run dev"},
		{[]string{"curl", "-H", "Authorization: secret"}, "curl"},
		{[]string{"env", "TOKEN=secret", "make"}, "env"},
		{[]string{"psql", "postgres://me:secret@host/db"}, "psql"},
	} {
		data := binary.LittleEndian.AppendUint32(nil, uint32(len(c.args)))
		data = append(data, "/path/to/it\x00\x00\x00"+strings.Join(c.args, "\x00")+"\x00HOME=/me\x00"...)
		if got := commandLabel(commandLine(data)); got != c.label {
			t.Errorf("%q is %q, not %q", c.args, got, c.label)
		}
	}
	if got := commandLine([]byte{1}); got != nil {
		t.Errorf("no command is %q", got)
	}
}

func TestPromptBeside(t *testing.T) {
	rows := []int{0, 4, 9}
	for _, c := range []struct {
		top     int
		forward bool
		row     int
		ok      bool
	}{{9, false, 4, true}, {6, false, 4, true}, {0, false, 0, false}, {0, true, 4, true}, {6, true, 9, true}, {9, true, 0, false}} {
		if row, ok := promptBeside(rows, c.top, c.forward); ok != c.ok || ok && row != c.row {
			t.Errorf("from %d, forward %v: %d, %v", c.top, c.forward, row, ok)
		}
	}
}

// zsh gives the first pane of o zsh, with none of the user's own setup.
func (o *opened) zsh() *pane {
	o.t.Helper()
	first := o.tabs.Peek()[0].focus.Peek()
	o.until("the terminal's focus", first.view.Focused)
	current.Shell = "/bin/zsh"
	o.restartPane(first)
	p := o.tabs.Peek()[0].focus.Peek()
	o.until("a prompt", func() bool { return p != first && p.idle() && strings.TrimSpace(p.term.Text()) != "" })
	return p
}

func (p *pane) idle() bool { return p.shellStatus().Phase == terminal.ShellIdle }

func plainZsh(t *testing.T) {
	t.Helper()
	setup := t.TempDir()
	write(t, filepath.Join(setup, ".zshrc"), "unset HISTFILE\nPS1='here> '\n")
	t.Setenv("ZDOTDIR", setup)
}

func TestCommandStatus(t *testing.T) {
	plainZsh(t)
	o := open(t, nil)
	p := o.zsh()
	p.term.Send([]byte("false\r"))
	o.until("the failure", func() bool { return p.result.Peek().code == 1 })
	p.term.Send([]byte("sleep 6; false\r"))
	o.until("the old result's end", func() bool { return p.result.Peek().outcome == outcomeNone })
	o.until("the time", func() bool { return p.elapsed.Peek() >= longCommand })
	o.until("the end", func() bool { r := p.result.Peek(); return r.outcome == outcomeFailed && r.took >= longCommand })
	if p.elapsed.Peek() != 0 {
		t.Error("the time still runs")
	}
}

// A long command that ends out of sight marks its session, unless the user
// has it off.
func TestLongCommandEnds(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	p := tab.focus.Peek()
	for _, c := range []struct {
		took   time.Duration
		code   int
		on     bool
		unread bool
	}{{11 * time.Second, 0, true, true}, {11 * time.Second, 1, true, true}, {11 * time.Second, 130, true, false}, {9 * time.Second, 1, true, false}, {11 * time.Second, 1, false, false}} {
		tab.unread.Set(false)
		current.CommandNotifications = c.on
		now := time.Now()
		p.began(now.Add(-c.took))
		o.ended(p, terminal.ShellStatus{ExitCode: c.code, HasExitCode: true}, now)
		if got := tab.unread.Peek(); got != c.unread {
			t.Errorf("%+v marks it %v", c, got)
		}
	}
}

func TestJump(t *testing.T) {
	plainZsh(t)
	o := open(t, nil)
	p := o.zsh()
	for _, n := range []string{"100", "60"} {
		p.term.Send([]byte("seq " + n + "\r"))
		o.until("the output", func() bool { return p.idle() && strings.HasSuffix(strings.TrimSpace(p.term.Text()), n+"\nhere>") })
	}
	rows := p.promptRows()
	if len(rows) != 3 {
		t.Fatalf("the prompts are on %v", rows)
	}
	lines := strings.Split(p.term.Text(), "\n")
	for i, want := range []string{"here> seq 100", "here> seq 60", "here>"} {
		if got := strings.TrimSpace(lines[rows[i]]); got != want {
			t.Errorf("row %d has %q, not %q", rows[i], got, want)
		}
	}
	top := func() int { return p.term.Viewport().Top }
	end := top()
	for _, c := range []struct {
		forward bool
		row     int
	}{{false, rows[1]}, {false, rows[0]}, {true, rows[1]}, {true, end}} {
		o.jump(p, c.forward)
		if got := top(); got != c.row {
			t.Errorf("forward %v goes to %d, not %d", c.forward, got, c.row)
		}
	}
}

func TestTemplate(t *testing.T) {
	plainZsh(t)
	o := open(t, nil)
	p := o.zsh()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "api", "x"), "")
	t.Cleanup(func() { // the other tests have these too
		_ = preferences.Set("projects", nil)
		saveTemplates(nil)
	})
	g := o.addProject(dir)
	current.Shell = "/bin/zsh"
	o.openTemplate(template{Name: "Work", Panes: savedLayout{
		Percent: 40, First: &savedLayout{Dir: "api", Command: "pwd; echo one"}, Second: &savedLayout{Dir: "gone", Command: "echo two"},
	}}, g)
	tab := o.tabs.Peek()[1]
	panes := tab.panes()
	if len(panes) != 2 || tab.group != g || panes[0] == p {
		t.Fatalf("opened %d panes", len(panes))
	}
	o.until("the commands", func() bool {
		return strings.Contains(panes[0].term.Text(), "/api\none\n") && strings.Contains(panes[1].term.Text(), "\ntwo\n")
	})

	// Saved again, it is the same but for what the user changes.
	o.startTemplate(tab)
	o.until("the dialog", func() bool { _, ok := o.tt.Find("Save Template"); return ok })
	o.draft.name.Set("Mine")
	o.draft.commands[panes[1]].Set("make 'a b'")
	saveTemplate(o.draft.template())
	saveTemplate(o.draft.template())
	saved := loadTemplates()
	if len(saved) != 1 || saved[0].Name != "Mine" || saved[0].Panes.Percent != 40 || saved[0].Panes.First.Dir != "api" ||
		saved[0].Panes.Second.Dir != "" || !slices.Equal(saved[0].Panes.commands(), []string{"make 'a b'"}) {
		t.Errorf("saved %+v", saved)
	}
}

func TestProjectCommands(t *testing.T) {
	for _, c := range []struct {
		files         map[string]string
		server, tests string
	}{
		{nil, "", ""},
		{map[string]string{"go.mod": ""}, "", "go test ./..."},
		{map[string]string{"go.mod": "", "main.go": ""}, "go run .", "go test ./..."},
		{map[string]string{"package.json": `{"scripts":{"start":"a","dev":"b","test":"c"}}`, "pnpm-lock.yaml": ""}, "pnpm run dev", "pnpm run test"},
		{map[string]string{"package.json": `{"scripts":{"start":"a"}}`}, "npm run start", ""},
		{map[string]string{"package.json": `{`}, "", ""},
		{map[string]string{"Cargo.toml": "", "src/main.rs": ""}, "cargo run", "cargo test"},
	} {
		dir := t.TempDir()
		for name, text := range c.files {
			write(t, filepath.Join(dir, name), text)
		}
		if server, tests := projectCommands(dir); server != c.server || tests != c.tests {
			t.Errorf("%v gives %q and %q", c.files, server, tests)
		}
	}
	if got := quoted([]string{"echo", "it's", "a/b.go", ""}); got != `echo 'it'\''s' a/b.go ''` {
		t.Errorf("quoted as %s", got)
	}
}
