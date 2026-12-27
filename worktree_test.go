package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func TestReported(t *testing.T) {
	is := func(want report, said string, all ...terminal.ProgramStatus) {
		t.Helper()
		if got := reported(all); got != want || got.String() != said {
			t.Errorf("%+v is %+v, %q", all, got, got)
		}
	}
	is(idleReport, "")
	is(idleReport, "", terminal.ProgramStatus{State: terminal.ProgramIdle})
	is(report{agentQuiet, "", "All green", unknown}, "", terminal.ProgramStatus{State: terminal.ProgramDone, Message: "All green"})
	is(report{agentWorking, "", "", 0}, "0%", terminal.ProgramStatus{State: terminal.ProgramWorking, HasProgress: true})
	is(report{agentWorking, "", "Running tests", 45}, "45%  Running tests", terminal.ProgramStatus{State: terminal.ProgramWorking, Title: "Running tests", Progress: 45, HasProgress: true})
	is(report{agentFailed, "", "Rate limited", unknown}, "Error: Rate limited", terminal.ProgramStatus{State: terminal.ProgramError, Message: "Rate limited"})
	is(report{agentBlocked, "permission", "", unknown}, "Asks permission", terminal.ProgramStatus{State: terminal.ProgramBlocked, Kind: "permission"})
	// The job that needs the user most, whose words lose what turns text.
	is(report{agentBlocked, "permission", "npm install left-pad", unknown}, "Permission: npm install left-pad",
		terminal.ProgramStatus{State: terminal.ProgramError, Message: "x"},
		terminal.ProgramStatus{ID: "a", State: terminal.ProgramBlocked, Kind: "permission"},
		terminal.ProgramStatus{ID: "b", State: terminal.ProgramBlocked, Kind: "permission", Message: "npm  install \u202eleft-pad"},
		terminal.ProgramStatus{ID: "c", State: terminal.ProgramWorking, Message: "y"})

	n := agentNotification("Claude", report{agentBlocked, "permission", "npm install", unknown}, "~/shop")
	if n.Title != "Claude asks permission" || n.Subtitle != "~/shop" || n.Body != "npm install" {
		t.Errorf("the notification is %+v", n)
	}
	if n = agentNotification("Codex", idleReport, "~/shop"); n.Title != "Codex finished" || n.Body != "~/shop" {
		t.Errorf("the notification is %+v", n)
	}
}

// What an agent tells shows in its session's row, and tells the user once
// it stays so, unless the agent did or the user has it off.
func TestAgentTells(t *testing.T) {
	o := open(t, nil)
	tab := o.tabs.Peek()[0]
	p := tab.focus.Peek()
	o.until("a prompt", func() bool { return strings.TrimSpace(p.term.Text()) != "" })
	working, asks := report{state: agentWorking, progress: 40}, report{state: agentBlocked, kind: "permission", text: "npm install", progress: unknown}
	settle := func() {
		for end := time.Now().Add(agentSettles + 200*time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			o.tt.Frame()
		}
	}

	low := tab.row.Bounds().H
	o.setReport(p, working)
	o.until("the progress", func() bool { _, ok := o.tt.Find("40%"); return ok })
	if o.waiting() != 0 {
		t.Error("one that works waits")
	}
	o.setReport(p, asks)
	o.until("the question", func() bool { _, ok := o.tt.Find("Permission: npm install"); return ok && tab.row.Bounds().H > low })
	if !tab.unread.Peek() || o.waiting() != 1 {
		t.Error("the question marks nothing")
	}
	settle()
	if p.agentNote == nil {
		t.Error("nothing tells of the question")
	}
	o.setReport(p, working)
	tab.unread.Set(false)
	if p.agentNote != nil || o.waiting() != 0 {
		t.Error("the answered question stays")
	}

	o.setReport(p, idleReport) // between two steps
	o.setReport(p, working)
	settle()
	if p.agentNote != nil {
		t.Error("a rest between two steps tells")
	}
	o.setReport(p, idleReport)
	o.notify(p, "Claude", "Done")
	settle()
	if p.agentNote != nil {
		t.Error("it is told twice")
	}
	time.Sleep(agentSettles)
	current.AgentNotifications = false
	o.setReport(p, working)
	o.setReport(p, report{state: agentFailed, progress: unknown})
	settle()
	if p.agentNote != nil || tab.mark() != markFailed {
		t.Errorf("turned off it tells, or its mark is %v", tab.mark())
	}
	tab.muted.Set(true)
	if o.waiting() != 0 {
		t.Error("a muted one waits")
	}
}

func TestBranchNamed(t *testing.T) {
	for typed, want := range map[string]string{
		"fix-login": "fix-login", " fix  the login ": "fix-the-login", "feature/one": "feature/one", "": "", "-x": "", "a..b": "", "a/": "", "/a": "",
		"a//b": "", ".a": "", "a/.b": "", "a.lock": "", "a.": "", "@": "", "a@{b": "", "a~1": "", "a:b": "", "HEAD": "", "вход": "вход",
	} {
		if got := branchNamed(typed); got != want {
			t.Errorf("%q names %q, not %q", typed, got, want)
		}
	}
}

// repo makes a repository with a commit, and a Trash of its own.
func repo(t *testing.T) (dir, bin string) {
	t.Helper()
	root := resolved(t.TempDir())
	dir, bin = filepath.Join(root, "shop"), filepath.Join(root, "bin")
	write(t, filepath.Join(dir, "api", "a.go"), "a\n")
	write(t, filepath.Join(dir, ".gitignore"), ".env\n")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"}, {"config", "user.name", "Ada"}, {"config", "user.email", "ada@example.com"}, {"config", "commit.gpgsign", "false"},
		{"add", "."}, {"commit", "-q", "-m", "One"},
	} {
		run(t, dir, args...)
	}
	was := trash
	trash = func(path string) error { return os.Rename(path, filepath.Join(bin, filepath.Base(path))) }
	t.Cleanup(func() { trash = was })
	return dir, bin
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(out)
}

func TestAddWorktree(t *testing.T) {
	dir, _ := repo(t)
	add := func(from, branch, want string) {
		t.Helper()
		at, err := addWorktree(from, branch)
		if err != nil {
			t.Fatal(err)
		}
		if at != want || gitBranch(at) != branch {
			t.Errorf("%s is at %s, on %s", branch, at, gitBranch(at))
		}
	}
	trees := dir + worktreesSuffix
	add(filepath.Join(dir, "api"), "feature/one", filepath.Join(trees, "feature-one", "api"))
	add(filepath.Join(trees, "feature-one"), "feature-one", filepath.Join(trees, "feature-one-2")) // from a worktree, its folder taken
	run(t, dir, "branch", "there")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "Two")
	add(dir, "there", filepath.Join(trees, "there"))
	if got := run(t, filepath.Join(trees, "there"), "log", "-1", "--format=%s"); got != "One" {
		t.Errorf("the branch that was there is at %s", got)
	}
	run(t, dir, "remote", "add", "origin", "/none")
	run(t, dir, "update-ref", "refs/remotes/origin/far", "HEAD~1")
	add(dir, "far", filepath.Join(trees, "far"))
	if got := run(t, dir, "rev-parse", "--abbrev-ref", "far@{upstream}"); got != "origin/far" {
		t.Errorf("it follows %s", got)
	}
	if _, err := addWorktree(dir, "main"); err == nil {
		t.Error("a branch is checked out twice")
	}
	r := readBranches(dir)
	if there, ok := r.branches["there"]; !ok || !there || !r.remote["far"] || r.branch != "main" {
		t.Errorf("the repository is %+v", r)
	}
	if tree, ok := linkedWorktree(filepath.Join(trees, "feature-one", "api")); !ok || tree != (worktree{"feature/one", filepath.Join(trees, "feature-one")}) {
		t.Errorf("the worktree is %v", tree)
	}
	if _, ok := linkedWorktree(filepath.Join(dir, "api")); ok {
		t.Error("the repository is a worktree")
	}
}

func TestRemoveWorktree(t *testing.T) {
	dir, bin := repo(t)
	add := func(branch string) string {
		t.Helper()
		at, err := addWorktree(dir, branch)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	gone := func(at string) bool {
		_, err := os.Stat(at)
		return os.IsNotExist(err) && !strings.Contains(run(t, dir, "worktree", "list"), at)
	}

	// All that is not committed is kept: in a stash, and what Git ignores in
	// the Trash.
	at := add("dirty")
	write(t, filepath.Join(at, "api", "a.go"), "changed\n")
	write(t, filepath.Join(at, "new", "b.go"), "new\n")
	write(t, filepath.Join(at, "new", "c.go"), "staged\n")
	run(t, at, "add", "new/c.go")
	write(t, filepath.Join(at, ".env"), "secret\n")
	if n, err := uncommitted(at); n != 3 || err != nil {
		t.Errorf("%d files are not committed, %v", n, err)
	}

	// When the folder can't go, all is as it was.
	works := trash
	trash = func(string) error { return errors.New("no Trash") }
	before := run(t, at, "status", "--porcelain")
	if err := removeWorktree(at, "dirty"); err == nil || run(t, at, "status", "--porcelain") != before || run(t, dir, "stash", "list") != "" {
		t.Errorf("failing with %v, it left %q", err, run(t, at, "status", "--porcelain"))
	}
	trash = works

	if err := removeWorktree(at, "dirty"); err != nil || !gone(at) {
		t.Fatalf("it is there still: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(at)); !os.IsNotExist(err) {
		t.Error("the empty folder of the worktrees stays")
	}
	if got := run(t, dir, "stash", "list", "--format=%s"); got != "On dirty: Relay: dirty" {
		t.Errorf("the stash is %q", got)
	}
	if data, _ := os.ReadFile(filepath.Join(bin, "dirty", ".env")); string(data) != "secret\n" {
		t.Error("the ignored file is lost")
	}
	run(t, dir, "checkout", "-q", "dirty") // the branch stays
	run(t, dir, "stash", "pop", "-q")
	for name, want := range map[string]string{"api/a.go": "changed\n", "new/b.go": "new\n", "new/c.go": "staged\n"} {
		if data, _ := os.ReadFile(filepath.Join(dir, name)); string(data) != want {
			t.Errorf("%s came back as %q", name, data)
		}
	}

	refused := func(what, at, why string) {
		t.Helper()
		if err := removeWorktree(at, "x"); err == nil || !strings.Contains(err.Error(), why) || !isFolder(at) {
			t.Errorf("%s: %v", what, err)
		}
	}
	refused("the repository", dir, "isn’t a worktree")
	at = add("locked")
	run(t, dir, "worktree", "lock", at)
	refused("a locked one", at, "locked")
	at = add("alone")
	run(t, at, "checkout", "-q", "--detach")
	run(t, at, "commit", "-q", "--allow-empty", "-m", "Alone")
	refused("commits on no branch", at, "no branch")
	at = add("merging")
	write(t, filepath.Join(gitDir(at), "MERGE_HEAD"), "")
	refused("a merge", at, "isn’t finished")
	at = add("nested")
	write(t, filepath.Join(at, "inner", "x"), "x")
	run(t, filepath.Join(at, "inner"), "init", "-q")
	refused("a repository within", at, "can’t stash all")
	if data, _ := os.ReadFile(filepath.Join(at, "inner", "x")); string(data) != "x" {
		t.Error("the repository within is lost")
	}
}

// A branch typed in the palette opens in a worktree of its own, with the
// agent chosen.
func TestTask(t *testing.T) {
	dir, _ := repo(t)
	plainZsh(t)
	o := open(t, nil)
	o.zsh()
	t.Cleanup(func() {
		_ = preferences.Set("projects", nil)
		_ = preferences.Set(worktreesKey, nil)
		foundTools.Store(nil)
	})
	g := o.addProject(dir)
	o.chooseWorktreeOf(g)
	o.until("the hint", func() bool { _, ok := o.tt.Find("A new branch starts from main"); return ok })
	time.Sleep(300 * time.Millisecond) // it looks for the tools of this Mac
	foundTools.Store(&[]aiTool{{name: "Echo CLI", commands: []string{"echo agent"}}})
	o.tt.Type("a..b")
	o.until("the refusal", func() bool { _, ok := o.tt.Find("Git doesn’t allow this branch name"); return ok })
	for range 4 {
		o.tt.Key(0, ui.KeyBackspace)
	}
	o.tt.Type("main")
	o.until("the taken branch", func() bool { _, ok := o.tt.Find("This branch is already checked out"); return ok })
	for range 4 {
		o.tt.Key(0, ui.KeyBackspace)
	}
	o.tt.Type("fix login")
	o.until("the lines", func() bool {
		_, agent := o.tt.AccessNamed("Create “fix-login” and Start Echo, from main")
		_, alone := o.tt.AccessNamed("Create “fix-login”, from main")
		return agent && alone
	})
	o.tt.Key(0, ui.KeyEnter)
	at := filepath.Join(dir+worktreesSuffix, "fix-login")
	o.until("the agent in the worktree", func() bool {
		tab := o.find(o.selected.Peek())
		return !o.palette.Peek() && o.making.Peek() == "" && tab != nil && tab.group == g && resolved(tab.dir()) == at && strings.Contains(tab.focus.Peek().term.Text(), "\nagent\n")
	})
	if made := loadWorktrees(); len(made) != 1 || made[0] != at {
		t.Errorf("Relay made %v", made)
	}
	p := o.find(o.selected.Peek()).focus.Peek()
	if open := panesIn([]*window{o.window}, at); len(open) != 1 || open[0] != p {
		t.Errorf("%d panes are open in it", len(open))
	}
	write(t, filepath.Join(at, "new.go"), "")
	if detail, action := removalText("fix-login", 2, []*pane{p}); action != "Stash and Remove" || !strings.HasPrefix(detail, "2 uncommitted files go into the Git stash “Relay: fix-login”.") {
		t.Errorf("it asks to %s: %s", action, detail)
	}
	o.removeTree(worktree{"fix-login", at})
	o.until("the end of the worktree", func() bool { return !isFolder(at) && len(gitWorktrees(dir)) == 0 })
	if len(loadWorktrees()) != 0 || len(panesIn([]*window{o.window}, at)) != 0 || !strings.Contains(run(t, dir, "stash", "list"), "Relay: fix-login") {
		t.Error("something of it is left")
	}
}
