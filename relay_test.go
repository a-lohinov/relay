package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGit(t *testing.T) {
	root := t.TempDir()
	repo, tree := filepath.Join(root, "repo"), filepath.Join(root, "tree")
	write(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/feature/one\n")
	write(t, filepath.Join(repo, "src", "a.go"), "")
	git := filepath.Join(repo, ".git", "worktrees", "tree")
	write(t, filepath.Join(git, "HEAD"), "ref: refs/heads/two\n")
	write(t, filepath.Join(git, "commondir"), "../..\n")
	write(t, filepath.Join(git, "gitdir"), filepath.Join(tree, ".git")+"\n")
	write(t, filepath.Join(tree, ".git"), "gitdir: "+git+"\n")
	for dir, want := range map[string]string{filepath.Join(repo, "src"): "feature/one", tree: "two", root: ""} {
		if got := gitBranch(dir); got != want {
			t.Errorf("the branch of %s is %q, not %q", dir, got, want)
		}
	}
	if got := gitWorktrees(tree); len(got) != 1 || got[0] != (worktree{"two", tree}) {
		t.Errorf("worktrees: %v", got)
	}
	write(t, filepath.Join(repo, ".git", "HEAD"), "0123456789abcdef\n")
	if got := gitBranch(repo); got != "0123456" {
		t.Errorf("a detached head is %q", got)
	}
}

// procargs is what macOS gives of a process (see programs).
func procargs(path string, args ...string) []byte {
	data := binary.LittleEndian.AppendUint32(nil, uint32(len(args)))
	return append(data, path+"\x00\x00\x00"+strings.Join(args, "\x00")+"\x00HOME=/Users/vim\x00"...)
}

func TestToolOf(t *testing.T) {
	for _, c := range []struct {
		want string
		data []byte
	}{
		{"Vim", procargs("/usr/bin/vim", "vim", "node.js")},
		{"Claude Code", procargs("/usr/local/bin/claude", "Claude")},
		{"Codex", procargs("/opt/homebrew/bin/node", "node", "/opt/homebrew/bin/codex")},
		{"Mole", procargs("/bin/bash", "/bin/bash", "/opt/homebrew/bin/mo", "status")},
		{"Python", procargs("/usr/bin/python3.12", "python3.12", "-c", "vim")},
		{"npm", procargs("/opt/homebrew/bin/node", "npm run dev")},
		{"", procargs("/bin/sleep", "sleep", "9")},
		{"", nil},
	} {
		if got := toolOf(programs(c.data)); got != c.want {
			t.Errorf("%q is %q, not %q", c.data, got, c.want)
		}
	}
}

func TestPrograms(t *testing.T) {
	names := map[string]bool{}
	for _, known := range [][]aiTool{aiTools, terminalPrograms} {
		for _, p := range known {
			if names[p.name] {
				t.Errorf("%s is there twice", p.name)
			}
			names[p.name] = true
			if p.logo == "" {
				continue
			}
			if _, err := ui.ParseSVG([]byte(p.logoSVG())); err != nil || p.logoSVG() == "" {
				t.Errorf("the logo of %s: %v", p.name, err)
			}
		}
	}
}

func TestLayout(t *testing.T) {
	a, b, c := &pane{id: "a"}, &pane{id: "b"}, &pane{id: "c"}
	order := func(l *layout) (out string) {
		for _, p := range l.panes() {
			out += p.id
		}
		return out
	}
	two := (&layout{pane: a}).with(a, &layout{first: &layout{pane: a}, second: &layout{pane: b}})
	three := two.with(a, &layout{vertical: true, first: &layout{pane: a}, second: &layout{pane: c}})
	if order(two) != "ab" || order(three) != "acb" {
		t.Errorf("split into %s and %s", order(two), order(three))
	}
	if w, h := three.room(); w != 2*paneMinWidth+paneGap || h != 2*paneMinHeight+paneGap {
		t.Errorf("needs %v × %v", w, h)
	}
	if l := three.with(b, nil); order(l) != "ac" || !l.vertical {
		t.Errorf("without b: %s", order(l))
	}
	if l := two.with(a, nil); l.pane != b {
		t.Error("the last pane is not b")
	}
	if three.with(&pane{}, nil) != three {
		t.Error("changed without the pane")
	}
}

func TestMatching(t *testing.T) {
	all := []action{{title: "Go to zsh", detail: "calm-reef"}, {title: "New Tab"}, {title: "New Window"}, {title: "Rename Tab"}}
	for query, want := range map[string]string{"": "Go to zsh,New Tab,New Window,Rename Tab", "new": "New Tab,New Window", "tab": "New Tab,Rename Tab", "reef zsh": "Go to zsh", "x": ""} {
		var got []string
		for _, a := range matching(all, query) {
			got = append(got, a.title)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%q finds %q", query, got)
		}
	}
}

func TestLicenses(t *testing.T) {
	for _, l := range settingsLibraries() {
		if len(l.Text) < 200 {
			t.Errorf("%s has no license", l.Name)
		}
	}
	logos, _ := os.ReadFile("logos/LICENSE")
	if kept, _ := licenseFiles.ReadFile("licenses/Logos.txt"); string(kept) != string(logos) {
		t.Error("licenses/Logos.txt is not logos/LICENSE")
	}
}

func TestShortPath(t *testing.T) {
	t.Setenv("HOME", "/Users/me")
	for path, want := range map[string]string{"/Users/me": "~", "/Users/me/dev": "~/dev", "/Users/meow": "/Users/meow", "/": "/"} {
		if got := shortPath(path); got != want {
			t.Errorf("%s is %s", path, got)
		}
	}
}

func TestWasOpaque(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() {
		_ = preferences.Set(settingsKey, nil)
		_ = preferences.Set(translucentKey, nil)
	})
	for _, c := range []struct {
		name       string
		saved, old any
		want       bool
	}{
		{"nothing saved", nil, nil, false},
		{"opaque, before the styles", map[string]any{"Translucent": false}, nil, true},
		{"opaque glass", map[string]any{"Translucent": false, "InterfaceStyle": "glass"}, nil, true},
		{"translucent", map[string]any{"Translucent": true, "InterfaceStyle": "classic"}, nil, false},
		{"the first versions' setting", nil, false, true},
		{"glass chosen since", map[string]any{"InterfaceStyle": "glass"}, false, false},
	} {
		_ = preferences.Set(settingsKey, c.saved)
		_ = preferences.Set(translucentKey, c.old)
		if got := wasOpaque(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSplitKeys(t *testing.T) {
	for keys, want := range map[string][]string{"⇧⌘D": {"⇧", "⌘", "D"}, "⌘,": {"⌘", ","}, "esc": {"esc"}, "": nil} {
		if got := splitKeys(keys); !slices.Equal(got, want) {
			t.Errorf("splitKeys(%q) = %q, want %q", keys, got, want)
		}
	}
}

func TestMarked(t *testing.T) {
	for _, c := range []struct{ text, query, want string }{
		{"New Tab", "new t", "[New T]ab"},
		{"New Worktree…", "new t", "[New] Worktree…"},
		{"New Worktree…", "tree new", "[New] Work[tree]…"},
		{"Настройки", "настр", "[Настр]ойки"},
		{"New Tab", "", "New Tab"},
	} {
		var got string
		for _, run := range marked(c.text, c.query, s.Attr{}) {
			if run.Style == (s.Attr{}) {
				got += run.Text
			} else {
				got += "[" + run.Text + "]"
			}
		}
		if got != c.want {
			t.Errorf("marked(%q, %q) = %q, want %q", c.text, c.query, got, c.want)
		}
	}
}
