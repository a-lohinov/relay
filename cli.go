package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

// commandScript is the command that opens a folder in Relay from another
// terminal, by a link that the system gives Relay.
//
//go:embed relay.zsh
var commandScript string

// commandName is the name of the command, and the scheme of the links: relay,
// or relay-dev for the test build, which mygo.json has too.
func commandName() string {
	return strings.ReplaceAll(strings.ToLower(mygo.App.Name()), " ", "-")
}

// commandFile is the command as it is installed.
func commandFile() []byte {
	return []byte(strings.NewReplacer("@APP@", mygo.App.Name(), "@NAME@", commandName(), "@FLAG@", commandFlag).Replace(commandScript))
}

// linkedFolder returns the folder that a link opens, relay://open?path=/a/b.
// Any web page can have one, so that it does no more than that: it neither
// runs a command nor says which to run.
func linkedFolder(link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || u.Host != "open" {
		return "", errors.New("Relay opens links such as relay://open?path=/Users/you/project.")
	}
	path := filepath.Clean(u.Query().Get("path"))
	if !filepath.IsAbs(path) {
		return "", errors.New("The link has no full path to a folder.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("There is no folder at “%s”.", shortPath(path))
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	return path, nil
}

// openLink opens the project that a link names, once Relay is ready.
func openLink(link string) {
	mygo.App.WhenReady(func() {
		dir, err := linkedFolder(link)
		if err != nil {
			go showError("Relay can’t open the link", err)
			return
		}
		w := windowWith(dir)
		w.win.Show()
		w.win.Focus()
		w.win.Update(func() { w.showProject(dir) })
	})
}

// windowWith returns the window that has sessions in the project at dir, or
// the one used last.
func windowWith(dir string) *window {
	last := lastWindow()
	if last.sessionIn(dir) != nil {
		return last
	}
	for _, w := range ordinary() {
		if w.sessionIn(dir) != nil {
			return w
		}
	}
	return last
}

// sessionIn returns a tab of the project at dir: the one shown, or the
// newest. nil when it has none.
func (w *window) sessionIn(dir string) *tab {
	var found *tab
	for _, t := range w.tabs.Peek() {
		if t.group.path == dir {
			found = t
			if t.id == w.selected.Peek() {
				break
			}
		}
	}
	return found
}

// showProject shows a tab of the project at dir, which it adds and opens one
// in if there is none.
func (w *window) showProject(dir string) {
	if t := w.sessionIn(dir); t != nil {
		w.show(t)
		return
	}
	w.newTab(w.addProject(dir))
}

// installCommand puts the command in a folder of the shell's PATH.
func (w *window) installCommand() {
	// The shell takes its time to tell the PATH, and the dialogs block.
	go func() {
		at, err := installIn(filepath.SplitList(shellPath()), commandFile())
		if errors.Is(err, errCanceled) {
			return
		}
		if err != nil {
			showError("Relay can’t install the “"+commandName()+"” command", err)
			return
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w.win, Type: mygo.MessageInfo, Message: "The “" + commandName() + "” command is installed",
			Detail: fmt.Sprintf("Type “%s .” in any terminal to open its folder as a project.\n\nThe command is at %s.", commandName(), shortPath(at)),
		})
	}()
}

var errCanceled = errors.New("canceled")

// installIn writes the command into one of the folders of path, and returns
// where: over an earlier one, or else in the first of the usual folders that
// the user may write to. Without any, macOS asks for an administrator.
func installIn(path []string, script []byte) (string, error) {
	home, _ := os.UserHomeDir()
	name := commandName()
	var dirs []string
	for _, dir := range path {
		if isCommand(filepath.Join(dir, name)) {
			dirs = append(dirs, dir)
		}
	}
	const system = "/usr/local/bin"
	for _, dir := range []string{filepath.Join(home, ".local/bin"), filepath.Join(home, "bin"), system, "/opt/homebrew/bin"} {
		if slices.Contains(path, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range dirs {
		at := filepath.Join(dir, name)
		if unix.Access(dir, unix.W_OK) != nil {
			continue
		}
		if _, err := os.Lstat(at); err == nil && !isCommand(at) {
			return "", taken(at)
		}
		return at, writeCommand(at, script)
	}
	at := filepath.Join(system, name)
	if _, err := os.Lstat(at); err == nil && !isCommand(at) {
		return "", taken(at)
	}
	return at, installAsAdmin(at, script)
}

func taken(at string) error {
	return fmt.Errorf("Another program is at %s. Move it away, then try again.", shortPath(at))
}

// isCommand is whether the file at path is Relay's command.
func isCommand(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && bytes.Contains(data[:min(len(data), 200)], []byte("Installed by "+mygo.App.Name()+"."))
}

// writeCommand writes the command to at, whole or not at all.
func writeCommand(at string, script []byte) error {
	f, err := os.CreateTemp(filepath.Dir(at), ".relay-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone once renamed
	_, err = f.Write(script)
	err = errors.Join(err, f.Chmod(0o755), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), at)
}

// installAsAdmin writes the command to at once macOS has an administrator's
// password.
func installAsAdmin(at string, script []byte) error {
	dir, err := os.MkdirTemp("", "relay-command-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	from := filepath.Join(dir, commandName())
	if err := os.WriteFile(from, script, 0o755); err != nil {
		return err
	}
	out, err := exec.Command("/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `do shell script "/bin/mkdir -p " & quoted form of item 3 of argv & " && /usr/bin/install -m 755 " & quoted form of item 1 of argv & " " & quoted form of item 2 of argv with prompt (item 4 of argv) with administrator privileges`,
		"-e", "end run",
		from, at, filepath.Dir(at), "Relay wants to install the “"+commandName()+"” command.").CombinedOutput()
	if err != nil {
		text := strings.TrimSpace(string(out))
		if strings.Contains(text, "-128") { // the user's Cancel
			return errCanceled
		}
		return errors.New(text)
	}
	return nil
}
