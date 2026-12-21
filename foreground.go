package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/egoist/mygo/ui"
)

// tabMark is the variable that a tab's shell gives what runs in it, by
// which Relay knows the tab of a program.
const tabMark = "RELAY_TAB"

var marks atomic.Int64

// newMark returns a mark that no other tab has, of this Relay or another.
func newMark() string { return fmt.Sprintf("%d.%d", os.Getpid(), marks.Add(1)) }

// toolNamed returns the AI tool of name, nil for none.
func toolNamed(name string) *aiTool {
	if i := slices.IndexFunc(aiTools, func(t aiTool) bool { return t.name == name }); i >= 0 {
		return &aiTools[i]
	}
	return nil
}

// icon is the logo of the AI tool that runs in t, or the terminal's icon.
func (t *tab) icon() *ui.SVG {
	if tool := toolNamed(t.tool.Get()); tool != nil {
		return tool.icon()
	}
	return terminalIcon
}

// runningTools returns the AI tools in the foreground of terminals, by the
// marks of their tabs.
func runningTools() map[string]string {
	found := map[string]string{}
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return found
	}
	for _, p := range procs {
		if p.Eproc.Tdev == -1 || p.Eproc.Tpgid != p.Eproc.Pgid {
			continue // of no terminal, or not in its foreground
		}
		data, err := unix.SysctlRaw("kern.procargs2", int(p.Proc.P_pid))
		if err != nil {
			continue
		}
		tool := toolOf(programs(data))
		if tool == "" {
			continue
		}
		if _, rest, ok := bytes.Cut(data, []byte("\x00"+tabMark+"=")); ok {
			mark, _, _ := bytes.Cut(rest, []byte{0})
			// The program the user ran leads its group. The others are those
			// it runs, as the servers of an AI tool, or of one pipeline.
			if _, ok := found[string(mark)]; !ok || p.Proc.P_pid == p.Eproc.Pgid {
				found[string(mark)] = tool
			}
		}
	}
	return found
}

// programs returns the names that the program of data may go by, which is
// what kern.procargs2 gives: the number of arguments, the path of the
// executable, the arguments and the environment. An interpreter goes by
// its script's too.
func programs(data []byte) []string {
	if len(data) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(data))
	path, rest, _ := bytes.Cut(data[4:], []byte{0})
	names := []string{filepath.Base(string(path))}
	args := strings.Split(string(bytes.TrimLeft(rest, "\x00")), "\x00")
	args = args[:min(max(argc, 0), len(args))]
	if len(args) == 0 {
		return names
	}
	names = append(names, filepath.Base(args[0]))
	switch base := names[0]; {
	case base == "node", base == "bun", base == "deno", base == "sh", base == "bash", strings.HasPrefix(strings.ToLower(base), "python"):
		for _, arg := range args[1:] {
			if !strings.HasPrefix(arg, "-") {
				name := filepath.Base(arg)
				names = append(names, strings.TrimSuffix(name, filepath.Ext(name)))
				break
			}
		}
	}
	return names
}

// toolOf returns the AI tool that goes by one of names, "" for none. The
// disk of a Mac tells no case apart: "Claude" runs claude.
func toolOf(names []string) string {
	for _, t := range aiTools {
		if slices.ContainsFunc(t.commands, func(c string) bool {
			return slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, c) })
		}) && t.configured() {
			return t.name
		}
	}
	return ""
}

// watchTools keeps the tools of the window's tabs until done closes.
func (w *window) watchTools(done <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			found := runningTools()
			w.c.Post(func() {
				for _, t := range w.tabs.Peek() {
					if t.tool.Peek() != found[t.mark] {
						t.tool.Set(found[t.mark])
					}
				}
			})
		case <-done:
			return
		}
	}
}
