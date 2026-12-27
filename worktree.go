package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
)

// git runs Git in dir and returns what it prints. Its error is what Git says.
// It waits for the shell the first time: not for the main thread.
func git(dir string, args ...string) (string, error) {
	path := programPath()
	program := "/usr/bin/git"
	for _, in := range path {
		if info, err := os.Stat(filepath.Join(in, "git")); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			program = filepath.Join(in, "git")
			break
		}
	}
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	// Hooks find their programs, and none asks for a password that nobody
	// sees. What Relay was started with may point to another repository.
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GIT_") || strings.HasPrefix(v, "PATH=")
	}), "PATH="+strings.Join(path, ":"), "GIT_TERMINAL_PROMPT=0")
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(said.String())
		if text == "" {
			text = err.Error()
		}
		return "", errors.New(text)
	}
	return out.String(), nil
}

// linkedWorktree returns the worktree that dir is in, if `git worktree add`
// made it. The repository's own folder is none.
func linkedWorktree(dir string) (worktree, bool) {
	git := gitDir(dir)
	if git == "" {
		return worktree{}, false
	}
	if _, err := os.Stat(filepath.Join(git, "commondir")); err != nil {
		return worktree{}, false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return worktree{branch: headOf(git), dir: dir}, true
		}
		dir = filepath.Dir(dir)
	}
}

// within is whether dir is the folder at base or in it.
func within(base, dir string) bool {
	rel, err := filepath.Rel(resolved(base), resolved(dir))
	return err == nil && filepath.IsLocal(rel)
}

// foundTools are the AI tools on this Mac, once known.
var foundTools atomic.Pointer[[]aiTool]

// findTools looks for the AI tools, which waits for the shell.
func findTools() {
	tools := installedTools()
	foundTools.Store(&tools)
}

// knownTools are the AI tools found so far.
func knownTools() []aiTool {
	if tools := foundTools.Load(); tools != nil {
		return *tools
	}
	return nil
}

// branchNamed is the name of a branch as the user typed it, with a dash for
// each space, or "" when Git takes no such name.
func branchNamed(typed string) string {
	name := strings.Join(strings.Fields(typed), "-")
	if name == "" || name == "@" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") || strings.Contains(name, "@{") || len(name) > 200 ||
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`~^:?*[\`, r) }) {
		return ""
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return ""
		}
	}
	return name
}

// repository is what the palette needs to know of the one a worktree is made
// in.
type repository struct {
	// dir is the folder that the worktree is made from: its commit is where
	// a new branch starts, and its place in the repository where the session
	// does.
	dir string
	// branch is the one in dir.
	branch string
	// branches are the local ones, by whether a worktree has them, and
	// remote the names of those that only a remote has.
	branches map[string]bool
	remote   map[string]bool
}

// readBranches is the repository of dir with its branches.
func readBranches(dir string) *repository {
	r := &repository{dir: dir, branch: gitBranch(dir), branches: map[string]bool{}, remote: map[string]bool{}}
	out, _ := git(dir, "for-each-ref", "--format=%(refname)%09%(worktreepath)", "refs/heads", "refs/remotes")
	for line := range strings.Lines(out) {
		ref, at, _ := strings.Cut(strings.TrimRight(line, "\n"), "\t")
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			r.branches[name] = at != ""
		} else if _, name, ok := strings.Cut(strings.TrimPrefix(ref, "refs/remotes/"), "/"); ok {
			r.remote[name] = true
		}
	}
	return r
}

// addWorktree makes a worktree of branch for the repository that dir is in,
// beside its folder, and returns the folder in it that dir is in the
// repository. A branch that is not there starts at the commit of dir.
func addWorktree(dir, branch string) (at string, err error) {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	top = strings.TrimRight(top, "\n")
	list, err := git(dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", err
	}
	// The first is the repository's own.
	first, _, _ := strings.Cut(list, "\x00")
	base := strings.TrimPrefix(first, "worktree ")
	if !filepath.IsAbs(base) || strings.Contains(base, "/.git/") { // a submodule's
		base = top
	}
	base = strings.TrimSuffix(base, ".git") + worktreesSuffix
	path := filepath.Join(base, strings.ReplaceAll(branch, "/", "-"))
	for n, free := 2, path; ; n++ {
		if _, err := os.Lstat(free); os.IsNotExist(err) {
			path = free
			break
		} else if err != nil {
			return "", err
		}
		free = fmt.Sprint(path, "-", n)
	}
	args := []string{"worktree", "add"}
	if _, err := git(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		args = append(args, path, branch)
	} else if on := remoteOf(dir, branch); on != "" {
		args = append(args, "--track", "-b", branch, path, on+"/"+branch)
	} else {
		args = append(args, "--no-track", "-b", branch, path, "HEAD")
	}
	if _, err := git(dir, args...); err != nil {
		return "", err
	}
	at = path
	if rel, err := filepath.Rel(resolved(top), resolved(dir)); err == nil && filepath.IsLocal(rel) && isFolder(filepath.Join(path, rel)) {
		at = filepath.Join(path, rel)
	}
	return at, nil
}

// worktreesSuffix ends the name of the folder with the worktrees that Relay
// makes, which is beside the repository's.
const worktreesSuffix = "-worktrees"

// remoteOf is the remote that has branch, "origin" before others, or "".
func remoteOf(dir, branch string) string {
	out, _ := git(dir, "remote")
	names := strings.Fields(out)
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == "origin":
			return -1
		case b == "origin":
			return 1
		}
		return 0
	})
	for _, name := range names {
		if _, err := git(dir, "show-ref", "--verify", "--quiet", "refs/remotes/"+name+"/"+branch); err == nil {
			return name
		}
	}
	return ""
}

// worktreesKey is the preference with the folders of the worktrees that Relay
// made, which it offers to remove once their last session closes.
const worktreesKey = "worktrees"

func loadWorktrees() []string {
	var made []string
	preferences.Get(worktreesKey, &made)
	return made
}

var worktreesMu sync.Mutex

// keepWorktree keeps that Relay made the worktree at path, or that it is gone.
func keepWorktree(path string, there bool) {
	worktreesMu.Lock()
	defer worktreesMu.Unlock()
	made := slices.DeleteFunc(loadWorktrees(), func(o string) bool { return o == path || !isFolder(o) })
	if there {
		made = append(made, path)
	}
	_ = preferences.Set(worktreesKey, made)
}

// uncommitted counts the files at path that differ from its last commit, new
// ones included.
func uncommitted(path string) (int, error) {
	out, err := git(path, "status", "--porcelain", "--untracked-files=all", "--no-renames")
	return strings.Count(out, "\n"), err
}

// removable is nil when the worktree at path can go without a loss, or says
// why it can't: what only its folder in the repository has would go too.
func removable(path string) error {
	at := gitDir(path)
	if _, ok := linkedWorktree(path); !ok {
		return errors.New("It isn’t a worktree that Git made beside a repository.")
	}
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(at, name))
		return err == nil
	}
	if has("locked") {
		return errors.New("It is locked. Run “git worktree unlock” first.")
	}
	for _, name := range []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG"} {
		if has(name) {
			return errors.New("A merge, rebase, or bisect isn’t finished there. Finish or abort it first.")
		}
	}
	if has("modules") {
		return errors.New("It has submodules, whose own commits would be lost. Remove it with Git.")
	}
	if _, err := git(path, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		on, err := git(path, "for-each-ref", "--contains", "HEAD", "--count=1", "refs/heads", "refs/remotes", "refs/tags")
		if err != nil {
			return err
		}
		if on == "" {
			return errors.New("Its last commits are on no branch. Make a branch for them first.")
		}
	}
	return nil
}

// trash moves the folder at path to the Trash.
var trash = func(path string) error { return mygo.Shell.TrashItem(path) }

// removeWorktree puts what is not committed in the worktree at path in a
// stash, its folder in the Trash, and takes it off the repository. The branch
// stays. When it fails, all is as it was.
func removeWorktree(path, name string) error {
	if err := removable(path); err != nil {
		return err
	}
	common, err := git(path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	common = strings.TrimRight(common, "\n")
	n, err := uncommitted(path)
	if err != nil {
		return err
	}
	stashed := false
	back := func(err error) error {
		if stashed {
			if _, again := git(path, "stash", "pop", "--index"); again != nil {
				return fmt.Errorf("%w\n\nThe changes are in the stash “%s”.", err, stashName(name))
			}
		}
		return err
	}
	if n > 0 {
		if _, err := git(path, "stash", "push", "--include-untracked", "--message", stashName(name)); err != nil {
			return err
		}
		stashed = true
		// A repository within it is not stashed, nor what is written there
		// still.
		if left, err := uncommitted(path); err != nil {
			return back(err)
		} else if left > 0 {
			return back(errors.New("Git can’t stash all of its changes. Commit or move them first."))
		}
	}
	if err := trash(path); err != nil {
		return back(err)
	}
	if _, err := git(common, "worktree", "remove", path); err != nil {
		return fmt.Errorf("Its folder is in the Trash, but Git still lists it: %w", err)
	}
	if up := filepath.Dir(path); strings.HasSuffix(up, worktreesSuffix) {
		_ = os.Remove(up) // only when it is empty
	}
	return nil
}

// stashName is the message of the stash with the changes of a worktree.
func stashName(name string) string { return "Relay: " + name }

// treeFolder is the folder whose repository the palette lists the worktrees
// of, and the group that their tabs go to: those of the group it was opened
// for, or of the tab shown.
func (w *window) treeFolder() (*group, string) {
	if g := w.treesOf; g != nil {
		return g, g.path
	}
	t := w.find(w.selected.Peek())
	if t == nil {
		return nil, ""
	}
	return t.group, t.dir()
}

// chooseWorktree shows the palette with the worktrees alone, and makes one
// for the name typed. It beeps outside of repositories.
func (w *window) chooseWorktree() { w.chooseWorktreeOf(nil) }

// chooseWorktreeOf is chooseWorktree for the project g, or for the tab shown.
func (w *window) chooseWorktreeOf(g *group) {
	w.treesOf = g
	_, dir := w.treeFolder()
	if gitDir(dir) == "" {
		mygo.Shell.Beep()
		return
	}
	w.repo.Set(&repository{dir: dir, branch: gitBranch(dir)})
	w.section = sectionWorktrees
	w.palette.Set(true)
	go func() {
		repo := readBranches(dir)
		w.c.Post(func() {
			if w.repo.Peek().dir == dir {
				w.repo.Set(repo)
			}
		})
		findTools() // one may be new
	}()
}

// taskActions are the lines that make a worktree for the branch typed: with
// each AI tool, and with a shell alone.
func (w *window) taskActions(typed string) []action {
	r := w.repo.Get()
	name := branchNamed(typed)
	if name == "" || r == nil {
		return nil
	}
	taken, there := r.branches[name]
	if taken || name == r.branch { // a worktree has it
		return nil
	}
	detail := "from " + r.branch
	switch {
	case there:
		detail = "on its branch"
	case r.remote[name]:
		detail = "on the remote’s branch"
	}
	line := func(title, command string, tool *aiTool) action {
		a := action{
			id: "task-" + command + " " + name + " " + detail, title: title, detail: detail, section: sectionTask, icon: branchIcon, stays: true,
			run: func() { w.startTask(name, command) },
		}
		if tool != nil {
			a.icon, a.program = tool.icon(), true
		}
		return a
	}
	var out []action
	for _, tool := range knownTools() {
		out = append(out, line("Create “"+name+"” and Start "+tool.shortName(), tool.commands[0], &tool))
	}
	return append(out, line("Create “"+name+"”", "", nil))
}

// startTask makes a worktree for branch and opens a tab in it, where command
// runs. The palette stays until then, or until the user closes it.
func (w *window) startTask(branch, command string) {
	if w.making.Peek() != "" {
		return
	}
	g, dir := w.treeFolder()
	w.making.Set(branch)
	w.c.Announce("Creating the worktree")
	go func() {
		at, err := addWorktree(dir, branch)
		made, _ := linkedWorktree(at)
		w.c.Post(func() {
			w.making.Set("")
			if w.closed {
				return
			}
			w.palette.Set(false)
			if err != nil {
				go showError("Relay can’t create the worktree “"+branch+"”", err)
				return
			}
			keepWorktree(made.dir, true)
			w.c.Post(func() { // once the palette has given the focus back
				if w.closed {
					return
				}
				if g != nil && !slices.Contains(w.groups.Peek(), g) {
					g = nil // removed meanwhile
				}
				if t := w.newTabAt(g, at); t != nil {
					w.run(t.focus.Peek(), command)
				}
			})
		})
	}()
}

// panesIn are the panes of all the windows whose shells are in the folder at
// path.
func panesIn(all []*window, path string) []*pane {
	var out []*pane
	for _, w := range all {
		for _, t := range w.tabs.Peek() {
			for _, p := range t.panes() {
				if dir := p.dir.Peek(); dir != "" && within(path, dir) {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// allWindows are the open windows.
func (w *window) allWindows() []*window {
	all := []*window{w}
	for _, o := range windows {
		if o != w {
			all = append(all, o)
		}
	}
	return all
}

// leftFolder offers to remove the worktree that dir is in, when Relay made it
// and the last of its panes closed.
func (w *window) leftFolder(dir string) {
	if dir == "" || w.closed {
		return
	}
	i := slices.IndexFunc(loadWorktrees(), func(path string) bool { return isFolder(path) && within(path, dir) })
	if i < 0 {
		return
	}
	tree, ok := linkedWorktree(loadWorktrees()[i])
	if !ok || len(panesIn(w.allWindows(), tree.dir)) > 0 {
		return
	}
	go func() {
		n, err := uncommitted(tree.dir)
		if err != nil || removable(tree.dir) != nil {
			return // the menu says why, when the user asks
		}
		w.c.Post(func() {
			if !w.closed && len(panesIn(w.allWindows(), tree.dir)) == 0 {
				w.askRemoval(tree, n, true)
			}
		})
	}()
}

// requestRemoval removes a worktree as the user asks, once they confirm it.
func (w *window) requestRemoval(tree worktree) {
	go func() {
		err := removable(tree.dir)
		n := 0
		if err == nil {
			n, err = uncommitted(tree.dir)
		}
		if err != nil {
			showError("Relay can’t remove the worktree “"+tree.branch+"”", err)
			return
		}
		w.c.Post(func() { w.askRemoval(tree, n, false) })
	}()
}

// askRemoval asks whether to remove tree, where n files are not committed.
// unasked is whether Relay offers it rather than the user asks.
func (w *window) askRemoval(tree worktree, n int, unasked bool) {
	detail, action := removalText(tree.branch, n, panesIn(w.allWindows(), tree.dir))
	no := "Cancel"
	if unasked {
		no = "Keep Worktree"
	}
	w.ask(question{"Remove the worktree “" + tree.branch + "”?", detail, action, no, unasked}, func() { w.removeTree(tree) })
}

// removalText says what removing the worktree of branch does to its n files
// that are not committed and to the panes open in it.
func removalText(branch string, n int, open []*pane) (detail, action string) {
	action = "Remove Worktree"
	var parts []string
	if n > 0 {
		action = "Stash and Remove"
		files := "1 uncommitted file goes"
		if n > 1 {
			files = fmt.Sprintf("%d uncommitted files go", n)
		}
		parts = append(parts, files+" into the Git stash “"+stashName(branch)+"”.")
	}
	parts = append(parts, "The folder moves to the Trash. The branch and its commits stay.")
	running := slices.DeleteFunc(slices.Clone(open), func(p *pane) bool { return !p.running.Peek() })
	switch {
	case len(running) == 1:
		parts = append(parts, "“"+running[0].name()+"” is still running there and ends.")
	case len(running) > 1:
		parts = append(parts, fmt.Sprintf("%d commands are still running there and end.", len(running)))
	case len(open) == 1:
		parts = append(parts, "The pane open there closes.")
	case len(open) > 1:
		parts = append(parts, fmt.Sprintf("The %d panes open there close.", len(open)))
	}
	return strings.Join(parts, " "), action
}

// removeTree closes the panes in tree and removes it.
func (w *window) removeTree(tree worktree) {
	made := slices.Contains(loadWorktrees(), tree.dir)
	keepWorktree(tree.dir, false) // not to ask again as they close
	open := panesIn(w.allWindows(), tree.dir)
	for _, p := range open {
		if p.owner == w {
			w.closePane(p)
		} else {
			p.owner.win.Update(func() { p.owner.closePane(p) })
		}
	}
	go func() {
		if len(open) > 0 {
			// Programs that ignore the hangup end after two seconds, and
			// none may write there as the folder goes.
			time.Sleep(2500 * time.Millisecond)
		}
		if err := removeWorktree(tree.dir, tree.branch); err != nil {
			if made && isFolder(tree.dir) {
				keepWorktree(tree.dir, true)
			}
			showError("Relay can’t remove the worktree “"+tree.branch+"”", err)
		}
	}()
}

// removeShown asks to remove the worktree of the focused pane, or beeps when
// it is in none.
func (w *window) removeShown(p *pane) {
	if tree, ok := linkedWorktree(p.dir.Peek()); ok {
		w.requestRemoval(tree)
	} else {
		mygo.Shell.Beep()
	}
}
