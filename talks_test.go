package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	talkA = "0f6c1c1e-7d0a-4c38-9f55-0a4f3f1d2b11"
	talkB = "019f0a52-3c1d-7e60-8a77-5b2b9f0c4d22"
	talkC = "019f0a52-3c1d-7e60-8a77-5b2b9f0c4d33"
)

func TestTalkCommand(t *testing.T) {
	for _, c := range []struct {
		talk talk
		want string
	}{
		{talk{}, ""},
		{talk{claudeName, talkA}, "claude --resume " + talkA},
		{talk{codexName, talkB}, "codex resume " + talkB},
		{talk{"Gemini", talkA}, ""},
		{talk{claudeName, talkA + "; rm x"}, ""},
		{talk{claudeName, "--help"}, ""},
	} {
		if got := c.talk.command(); got != c.want {
			t.Errorf("%v gives %q", c.talk, got)
		}
	}
}

// Claude Code's file tells the conversation of a process, but not one that a
// process before it with the same ID left, nor one without a word.
func TestClaudeTalk(t *testing.T) {
	if os.Getenv("RELAY_TEST_SLEEPS") != "" { // the process below
		time.Sleep(time.Minute)
		return
	}
	home := t.TempDir()
	// The system hides the environment of its own programs, as sleep.
	cmd := exec.Command(os.Args[0], "-test.run", "^TestClaudeTalk$")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+home, "RELAY_TEST_SLEEPS=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	pid := int32(cmd.Process.Pid)
	for end := time.Now().Add(5 * time.Second); agentHome(pid, "CLAUDE_CONFIG_DIR", ".claude") != home; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the process does not tell its folder")
		}
	}
	ask := func() (talk, bool) {
		r := running{tool: claudeName, pid: pid}
		r.asksClaude()
		if r.talks && (!r.tells || r.does != report{state: agentBlocked, kind: "permission", progress: unknown}) {
			t.Errorf("it tells %v", r.does)
		}
		return r.talk, r.talks
	}
	says := func(started time.Time) {
		write(t, filepath.Join(home, "sessions", fmt.Sprint(pid, ".json")), fmt.Sprintf(`{"pid":%d,"sessionId":%q,"startedAt":%d,"kind":"interactive","status":"waiting","waitingFor":"permission prompt"}`, pid, talkA, started.UnixMilli()))
	}
	if _, ok := ask(); ok {
		t.Error("told without a file")
	}
	says(time.Now().Add(time.Second))
	if got, ok := ask(); !ok || got.id != "" {
		t.Errorf("a conversation without a word is %v", got)
	}
	write(t, filepath.Join(home, "projects", "-x", talkA+".jsonl"), "{}\n")
	if got, ok := ask(); !ok || got != (talk{claudeName, talkA}) {
		t.Errorf("the conversation is %v", got)
	}
	says(time.Now().Add(-time.Hour))
	if got, ok := ask(); ok {
		t.Errorf("the file of another process tells %v", got)
	}
}

func TestProcVariable(t *testing.T) {
	data, err := unix.SysctlRaw("kern.procargs2", os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if got := procVariable(data, "PATH"); got == "" || !strings.Contains(got, "/") {
		t.Errorf("PATH is %q", got)
	}
	if got := procVariable(data, "NO_SUCH_VARIABLE"); got != "" {
		t.Errorf("one that is not set is %q", got)
	}
}

func TestCodexTurns(t *testing.T) {
	home, dir, at := t.TempDir(), t.TempDir(), time.Now()
	log := func(id, dir, source string, turns ...time.Time) {
		text := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q,"source":%s}}`+"\n", id, dir, source)
		for _, turn := range turns {
			text += fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started"}}`+"\n", turn.UTC().Format(time.RFC3339Nano))
		}
		write(t, filepath.Join(home, "sessions", "2026", "01", "02", "rollout-"+id+".jsonl"), text)
	}
	other := "019f0a52-3c1d-7e60-8a77-5b2b9f0c4d4"
	log(talkB, dir, `"cli"`, at.Add(-time.Hour), at.Add(300*time.Millisecond))
	log(other+"4", t.TempDir(), `"cli"`, at)              // elsewhere
	log(other+"5", dir, `"cli"`, at.Add(-20*time.Second)) // another turn
	log(other+"6", dir, `{"subagent":"review"}`, at)
	if got := codexTurns(home, dir, at); !slices.Equal(got, []string{talkB}) {
		t.Errorf("the conversations are %v", got)
	}
	log(talkC, dir, `"cli"`, at.Add(-time.Second))
	if got := codexTurns(home, dir, at); len(got) != 2 {
		t.Errorf("of two that began at once, found %v", got)
	}
}

// An agent goes on with its conversation at the next launch, unless the user
// left it.
func TestResume(t *testing.T) {
	plainZsh(t)
	bin, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\necho \"args $*\"\nread x\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(os.Getenv("ZDOTDIR"), ".zshrc"), "unset HISTFILE\nPS1='here> '\nPATH="+bin+":$PATH\n")
	last := talk{claudeName, talkA}
	o := open(t, nil)
	current.Shell = "/bin/zsh"
	saved := savedWindow{Groups: []savedGroup{{Name: "x", Tabs: []savedTab{{Shown: true, Panes: savedLayout{Dir: dir, Agent: last.agent, Conversation: last.id}}}}}}
	restored := func() *pane {
		o.restore(saved)
		tabs := o.tabs.Peek()
		return tabs[len(tabs)-1].focus.Peek()
	}
	p := restored()
	if p.talk.Peek() != last {
		t.Fatalf("at first it has %v", p.talk.Peek())
	}
	o.until("the agent", func() bool { return strings.Contains(p.term.Text(), "args --resume "+talkA) })
	if got := (&layout{pane: p}).saved(); got.Agent != last.agent || got.Conversation != last.id {
		t.Errorf("saved %+v", got)
	}
	p.term.Send([]byte("\r"))
	o.until("the end of it", func() bool { return p.talk.Peek() == talk{} })

	current.RestoreAgents = false
	if p := restored(); p.talk.Peek() != (talk{}) || p.pending != "" {
		t.Errorf("turned off, it has %v and runs %q", p.talk.Peek(), p.pending)
	}
}

// The list has the agents that wait first, and tells how long each does what
// it does.
func TestAgents(t *testing.T) {
	o := open(t, nil)
	var panes []*pane
	for range 5 {
		o.newTab(nil)
		tabs := o.tabs.Peek()
		panes = append(panes, tabs[len(tabs)-1].focus.Peek())
	}
	now := time.Now()
	for i, c := range []struct {
		tool string
		r    report
		ago  time.Duration
	}{
		{claudeName, report{progress: unknown}, time.Minute},
		{codexName, report{state: agentWorking, progress: unknown}, 3 * time.Minute},
		{claudeName, report{agentBlocked, "permission", "npm install", unknown}, 2 * time.Minute},
		{codexName, report{state: agentFailed, progress: unknown}, 9 * time.Minute},
		{"", report{state: agentWorking, progress: unknown}, time.Hour},
	} {
		p := panes[i]
		p.tool.Set(c.tool)
		p.report.Set(c.r)
		p.since, p.foundAt = now.Add(-c.ago), now
	}
	rows := agentRows([]*window{o.window})
	var got []string
	for _, a := range rows {
		got = append(got, fmt.Sprint(a.stage, ": ", trayDetail(a, now)))
	}
	want := []string{"Waiting for You: Error · 9m", "Waiting for You: Permission: npm install · 2m", "Working: Working · 3m", "Idle: Idle · 1m"}
	if !slices.Equal(got, want) {
		t.Errorf("the agents are\n%s", strings.Join(got, "\n"))
	}
	if got := tally(rows); got != "2 waiting, 1 working" {
		t.Errorf("the tally is %q", got)
	}

	// A wait for an answer is a part of the work.
	p := panes[1]
	began := p.since
	p.worked = began
	o.setReport(p, report{state: agentBlocked, progress: unknown})
	if p.since == began {
		t.Error("the wait began with the work")
	}
	o.setReport(p, report{state: agentWorking, progress: unknown})
	if p.since != began {
		t.Error("the work began again after an answer")
	}
	p.reveal()
	if o.selected.Peek() != p.tab.id || p.tab.focus.Peek() != p {
		t.Error("the agent does not show")
	}
}
