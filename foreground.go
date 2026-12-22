package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/egoist/mygo/ui"
)

// ttyTitle starts the title by which Relay tells a tab its terminal's
// device: the terminal plugin does not say which its shell got.
const ttyTitle = "relay-tty:"

// toolNamed returns the program of name, an AI tool or another, nil for
// none.
func toolNamed(name string) *aiTool {
	for _, known := range [][]aiTool{aiTools, terminalPrograms} {
		if i := slices.IndexFunc(known, func(t aiTool) bool { return t.name == name }); i >= 0 {
			return &known[i]
		}
	}
	return nil
}

func isAI(name string) bool {
	return slices.ContainsFunc(aiTools, func(t aiTool) bool { return t.name == name })
}

// icon is the logo of the program that runs in p, or the terminal's icon.
func (p *pane) icon() *ui.SVG {
	if tool := toolNamed(p.tool.Get()); tool != nil {
		return tool.icon()
	}
	return terminalIcon
}

// announced are the shells that were told their devices, by their IDs.
var announced sync.Map

// announce writes the title with its device to the terminal of a shell,
// once, as a program in it would. The tab takes it in titled.
func announce(shell int32, dev int32) {
	if _, done := announced.LoadOrStore(shell, true); done {
		return
	}
	path := fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(uint32(dev))))
	var st unix.Stat_t
	if unix.Stat(path, &st) != nil || st.Rdev != dev {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "\x1b]2;%s%d\a", ttyTitle, dev)
}

// runningTools returns the programs that Relay knows in the foreground of
// its tabs' terminals, by the devices of these.
func runningTools() map[int32]string {
	found := map[int32]string{}
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return found
	}
	for _, shell := range procs {
		// The shells are Relay's own children, each leading a terminal.
		if int(shell.Eproc.Ppid) != os.Getpid() || shell.Eproc.Tdev == -1 || shell.Eproc.Pgid != shell.Proc.P_pid {
			continue
		}
		announce(shell.Proc.P_pid, shell.Eproc.Tdev)
		if shell.Eproc.Tpgid == shell.Eproc.Pgid {
			continue // at its prompt
		}
		if tool := foreground(shell.Eproc.Tdev); tool != "" {
			found[shell.Eproc.Tdev] = tool
		}
	}
	return found
}

// foreground returns the program in the foreground of the terminal dev, ""
// for none that Relay knows: the one that leads its group, which the user
// ran. The others are what that runs, as the servers of an AI tool: one
// counts only when the leader is unknown, or starts an AI tool, as npx.
func foreground(dev int32) string {
	// All of the terminal's, as some run as root: top does.
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.tty", int(dev))
	if err != nil {
		return ""
	}
	leader, other := "", ""
	for _, p := range procs {
		if p.Eproc.Tpgid != p.Eproc.Pgid {
			continue
		}
		names := []string{unix.ByteSliceToString(p.Proc.P_comm[:])}
		if data, err := unix.SysctlRaw("kern.procargs2", int(p.Proc.P_pid)); err == nil {
			names = programs(data)
		}
		tool := toolOf(names)
		switch {
		case p.Proc.P_pid == p.Eproc.Pgid:
			leader = tool
		case other == "" || isAI(tool) && !isAI(other):
			other = tool
		}
	}
	if leader == "" || isAI(other) && !isAI(leader) {
		return other
	}
	return leader
}

// programs returns the names that the program of data may go by, the most
// telling first. data is what kern.procargs2 gives: the number of arguments,
// the path of the executable, the arguments and the environment. An
// interpreter goes by its script's first.
func programs(data []byte) []string {
	if len(data) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(data))
	path, rest, _ := bytes.Cut(data[4:], []byte{0})
	base := filepath.Base(string(path))
	args := strings.Split(string(bytes.TrimLeft(rest, "\x00")), "\x00")
	args = args[:min(max(argc, 0), len(args))]
	var names []string
	if len(args) > 0 {
		switch interpreter, _ := versionless(strings.ToLower(base)); interpreter {
		case "node", "bun", "deno", "sh", "bash", "zsh", "python", "ruby", "perl":
			for _, arg := range args[1:] {
				if arg == "-c" || arg == "-e" || arg == "-p" {
					break // code follows, not a script
				}
				if arg != "" && !strings.HasPrefix(arg, "-") {
					name := filepath.Base(arg)
					names = append(names, strings.TrimSuffix(name, filepath.Ext(name)))
					break
				}
			}
		}
		// A program may write a title over them, as "npm exec name".
		if words := strings.Fields(args[0]); len(words) > 0 {
			names = append(names, filepath.Base(words[0]))
		}
	}
	return append(names, base)
}

// versionless returns name without the version it ends in, and whether it
// had one.
func versionless(name string) (string, bool) {
	short := strings.TrimRight(name, "0123456789.")
	return short, short != "" && short != name
}

// toolOf returns the program that goes by the first of names that Relay
// knows, "" for none. The disk of a Mac tells no case apart: "Claude" runs
// claude.
func toolOf(names []string) string {
	for _, name := range names {
		if tool := toolByCommand(name); tool != "" {
			return tool
		}
		if short, ok := versionless(name); ok {
			if tool := toolByCommand(short); tool != "" {
				return tool
			}
		}
	}
	return ""
}

func toolByCommand(name string) string {
	for _, known := range [][]aiTool{aiTools, terminalPrograms} {
		for _, t := range known {
			if slices.ContainsFunc(t.commands, func(c string) bool { return strings.EqualFold(name, c) }) && t.configured() {
				return t.name
			}
		}
	}
	return ""
}

// briefly is how long a program runs before it shows, unless it is there to
// stay: those that are over at once, as git status, leave the tab as it is.
const briefly = 400 * time.Millisecond

// lookIn has watchTools look what runs after each of the times.
func (w *window) lookIn(after ...time.Duration) {
	for _, d := range after {
		time.AfterFunc(d, func() {
			select {
			case w.looks <- struct{}{}:
			default: // it is about to
			}
		})
	}
}

// watchTools keeps the programs of the window's panes until done closes.
// Shells tell as commands start and end; it looks every second as well, for
// those that don't, and for what programs start.
func (w *window) watchTools(done <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-w.looks:
		case <-done:
			return
		}
		found, at := runningTools(), time.Now()
		w.c.Post(func() {
			for _, t := range w.tabs.Peek() {
				for _, p := range t.panes() {
					if p.tty != 0 {
						p.runs(found[p.tty], at)
					}
				}
			}
		})
	}
}

// runs takes the program found in p at a time, "" for none.
func (p *pane) runs(name string, at time.Time) {
	if p.found != name {
		p.found, p.foundAt = name, at
	}
	if name != "" && !isAI(name) && !toolNamed(name).stays && at.Sub(p.foundAt) < briefly {
		name = ""
	}
	if p.tool.Peek() != name {
		p.tool.Set(name)
	}
}
