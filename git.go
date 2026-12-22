package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// gitDir returns the Git directory of the repository that dir is in, "" for
// none. A worktree's is its own, within the repository's.
func gitDir(dir string) string {
	for filepath.IsAbs(dir) {
		path := filepath.Join(dir, ".git")
		if info, err := os.Stat(path); err == nil {
			if info.IsDir() {
				return path
			}
			// A worktree or a submodule names it: "gitdir: path".
			data, _ := os.ReadFile(path)
			if to, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: "); ok {
				if !filepath.IsAbs(to) {
					to = filepath.Join(dir, to)
				}
				return to
			}
			return ""
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

// gitBranch returns the branch checked out where dir is, the start of the
// commit's hash when none is, and "" outside of repositories.
func gitBranch(dir string) string {
	git := gitDir(dir)
	if git == "" {
		return ""
	}
	return headOf(git)
}

func headOf(git string) string {
	data, _ := os.ReadFile(filepath.Join(git, "HEAD"))
	head := strings.TrimSpace(string(data))
	if ref, ok := strings.CutPrefix(head, "ref: "); ok {
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	return head[:min(len(head), 7)]
}

// worktree is another checkout of a repository.
type worktree struct{ branch, dir string }

// gitWorktrees returns the worktrees that `git worktree add` made of the
// repository at dir and that still exist.
func gitWorktrees(dir string) []worktree {
	git := gitDir(dir)
	if git == "" {
		return nil
	}
	if common, err := os.ReadFile(filepath.Join(git, "commondir")); err == nil {
		to := strings.TrimSpace(string(common))
		if !filepath.IsAbs(to) {
			to = filepath.Join(git, to)
		}
		git = to
	}
	files, _ := filepath.Glob(filepath.Join(git, "worktrees", "*", "gitdir"))
	var out []worktree
	for _, file := range files {
		data, _ := os.ReadFile(file)
		at := filepath.Dir(strings.TrimSpace(string(data)))
		if info, err := os.Stat(at); err != nil || !info.IsDir() || !filepath.IsAbs(at) {
			continue
		}
		out = append(out, worktree{branch: headOf(filepath.Dir(file)), dir: at})
	}
	slices.SortFunc(out, func(a, b worktree) int { return strings.Compare(a.branch, b.branch) })
	return out
}

// refreshBranch reads the branch of p's folder again.
func (w *window) refreshBranch(p *pane) {
	dir := p.dir.Peek()
	go func() {
		branch := gitBranch(dir)
		w.c.Post(func() {
			if p.dir.Peek() == dir {
				p.branch.Set(branch)
			}
		})
	}()
}
