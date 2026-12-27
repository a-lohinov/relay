package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// The agents whose conversations Relay can bring back.
const (
	claudeName = "Claude Code"
	codexName  = "Codex"
)

// talk is a conversation with an agent, by the ID it has there. The zero one
// is none.
type talk struct{ agent, id string }

// talkID is what the IDs are like. Nothing else goes to a shell.
var talkID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// command is what goes on with the conversation, "" for none.
func (t talk) command() string {
	if !talkID.MatchString(t.id) {
		return ""
	}
	switch t.agent {
	case claudeName:
		return "claude --resume " + t.id
	case codexName:
		return "codex resume " + t.id
	}
	return ""
}

// resumes has p go on with t once its shell is ready.
func (w *window) resumes(p *pane, t talk) {
	p.talk.Set(t)
	w.run(p, t.command())
}

// follows takes what runs in p now: what it does, where it tells, and its
// conversation, for the next launch to go on with. Codex is followed as it
// works (see followCodex).
func (w *window) follows(p *pane, now running) {
	p.tells = now.tells
	if p.tells && !p.reports {
		w.setReport(p, now.does)
	}
	switch {
	case now.tool == claudeName && now.talks:
		p.talk.Set(now.talk)
	case now.tool == codexName && p.talk.Peek().id == "":
		// The one that the user asked for by its ID.
		if i := slices.Index(now.command, "resume"); i >= 0 && i+1 < len(now.command) && talkID.MatchString(now.command[i+1]) {
			p.talk.Set(talk{codexName, now.command[i+1]})
		}
	}
}

// claudeFile is what a Claude Code tells of itself, in a file that it writes as
// it starts and as something of it changes.
type claudeFile struct {
	PID       int32  `json:"pid"`
	SessionID string `json:"sessionId"` // which /clear and /resume change
	StartedAt int64  `json:"startedAt"` // in milliseconds
	Kind      string `json:"kind"`
	// Status is "busy", "idle" or "waiting", for what WaitingFor says. Older
	// versions have none.
	Status     string `json:"status"`
	WaitingFor string `json:"waitingFor"`
}

// claudeFileOf is the file of the process pid, which has its settings in home.
func claudeFileOf(pid int32, home string) (file claudeFile, ok bool) {
	data, err := os.ReadFile(filepath.Join(home, "sessions", strconv.Itoa(int(pid))+".json"))
	if err != nil || json.Unmarshal(data, &file) != nil || file.PID != pid || file.Kind != "interactive" {
		return claudeFile{}, false
	}
	// Files of those that were killed stay, and process IDs come again.
	p, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
	return file, err == nil && file.StartedAt >= p.Proc.P_starttime.Sec*1000
}

// does is what the file says that it does, false when it does not say.
func (f claudeFile) does() (report, bool) {
	r := report{progress: unknown}
	switch f.Status {
	case "idle":
	case "busy":
		r.state = agentWorking
	case "waiting":
		r.state = agentBlocked
		switch {
		case strings.Contains(f.WaitingFor, "permission"):
			r.kind = "permission"
		case strings.Contains(f.WaitingFor, "input"):
			r.kind = "question"
		}
	default:
		return report{}, false
	}
	return r, true
}

// asksClaude has r tell what the Claude Code that it is tells of itself. A
// conversation without a word yet, which cannot be resumed, is none.
func (r *running) asksClaude() {
	home := agentHome(r.pid, "CLAUDE_CONFIG_DIR", ".claude")
	file, ok := claudeFileOf(r.pid, home)
	if !ok {
		return
	}
	r.does, r.tells = file.does()
	if !talkID.MatchString(file.SessionID) {
		return
	}
	r.talks = true
	if logs, _ := filepath.Glob(filepath.Join(globQuoted(home), "projects", "*", file.SessionID+".jsonl")); len(logs) > 0 {
		r.talk = talk{claudeName, file.SessionID}
	}
}

// agentHome is the folder of the agent that is the process pid: the one that
// variable names, or name in the home folder.
func agentHome(pid int32, variable, name string) string {
	if data, err := unix.SysctlRaw("kern.procargs2", int(pid)); err == nil {
		if dir := procVariable(data, variable); filepath.IsAbs(dir) {
			return dir
		}
	}
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, name)
}

// procVariable is a variable of the environment in data (see programs), ""
// where it is not set or not told.
func procVariable(data []byte, name string) string {
	_, args := procArgs(data)
	skip := 0
	for _, arg := range args {
		skip += len(arg) + 1
	}
	if len(data) < 4 {
		return ""
	}
	_, rest, _ := bytes.Cut(data[4:], []byte{0})
	rest = bytes.TrimLeft(rest, "\x00")
	for v := range bytes.SplitSeq(rest[min(skip, len(rest)):], []byte{0}) {
		if value, ok := bytes.CutPrefix(v, []byte(name+"=")); ok {
			return string(value)
		}
	}
	return ""
}

// globQuoted is path as a pattern that only it matches.
func globQuoted(path string) string {
	return regexp.MustCompile(`[*?\[\\]`).ReplaceAllString(path, `\$0`)
}

// followCodex finds the conversation of the Codex in p, which began to work at
// a time. Codex does not say which it is, and a server that all of them share
// holds it. But it logs when each turn began: the conversation is the one in
// this folder with a turn from then. When there are several, as with two
// panes that began at once, p has none until its next turn tells.
func (w *window) followCodex(p *pane, at time.Time) {
	p.turn++
	turn := p.turn
	look := func(after time.Duration) {
		time.AfterFunc(after, func() {
			w.c.Post(func() {
				if w.closed || p.turn != turn || p.tool.Peek() != codexName {
					return
				}
				dir, pid, own := p.dir.Peek(), p.pid, p.talk.Peek().id
				var others []string
				for _, t := range w.tabs.Peek() {
					for _, o := range t.panes() {
						if o != p && o.talk.Peek().id != "" {
							others = append(others, o.talk.Peek().id)
						}
					}
				}
				go func() {
					ids := codexTurns(agentHome(pid, "CODEX_HOME", ".codex"), dir, at)
					ids = slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(others, id) })
					if len(ids) == 0 {
						return // not logged yet, or no turn
					}
					id := ""
					if len(ids) == 1 || slices.Contains(ids, own) {
						id = ids[0]
						if slices.Contains(ids, own) {
							id = own
						}
					}
					w.c.Post(func() {
						if p.turn == turn && p.tool.Peek() == codexName {
							p.talk.Set(talk{codexName, id})
						}
					})
				}()
			})
		})
	}
	look(1500 * time.Millisecond)
	look(6 * time.Second)
}

// turnSlack is how far the time that Codex logs for a turn may be from when
// its terminal says that it works.
const turnSlack = 2 * time.Second

// codexTurns are the conversations in dir, of those that home keeps, that
// have a turn of the user's from about a time.
func codexTurns(home, dir string, at time.Time) []string {
	var ids []string
	_ = filepath.WalkDir(filepath.Join(home, "sessions"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		if info, err := d.Info(); err != nil || info.ModTime().Before(at.Add(-turnSlack)) {
			return nil
		}
		if id := codexLogOf(path, dir); id != "" && !slices.Contains(ids, id) && turnAbout(tail(path, 4<<20), at) {
			ids = append(ids, id)
		}
		return nil
	})
	return ids
}

// codexLogOf is the ID of the conversation in the log at path, "" for one that
// is not the user's in dir, as those of subagents.
func codexLogOf(path, dir string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadBytes('\n')
	var first struct {
		Type    string
		Payload struct {
			ID     string
			CWD    string
			Thread string `json:"thread_source"`
			Source any
		}
	}
	if json.Unmarshal(line, &first) != nil || first.Type != "session_meta" || !talkID.MatchString(first.Payload.ID) {
		return ""
	}
	_, named := first.Payload.Source.(string) // that of a subagent says whose
	if !named || first.Payload.Thread != "" && first.Payload.Thread != "user" || !sameFolder(first.Payload.CWD, dir) {
		return ""
	}
	return first.Payload.ID
}

// turnAbout is whether a turn in the lines of a log began about a time.
func turnAbout(log []byte, at time.Time) bool {
	for line := range bytes.SplitSeq(log, []byte("\n")) {
		if !bytes.Contains(line, []byte("_started")) {
			continue
		}
		var event struct {
			Timestamp time.Time
			Payload   struct{ Type string }
		}
		if json.Unmarshal(line, &event) != nil || event.Payload.Type != "task_started" && event.Payload.Type != "turn_started" {
			continue
		}
		if event.Timestamp.Sub(at).Abs() <= turnSlack {
			return true
		}
	}
	return false
}

// sameFolder is whether two paths are of one folder.
func sameFolder(a, b string) bool {
	if a == b {
		return true
	}
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}
