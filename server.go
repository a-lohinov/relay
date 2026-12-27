package main

import (
	"bufio"
	"cmp"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"golang.org/x/sys/unix"
)

// The server keeps the shells of Relay's panes, for what runs in them to go on
// while Relay is closed, crashed or being updated. It is Relay's own program,
// started with serverFlag, which shows nothing and ends once it has no shell
// left. A pane is connected to its shell by a socket of its own (see link).
//
// The one that runs may be older than the Relay that connects to it: messages
// may gain fields and kinds, which others leave aside, and never change them.

// serverFlag starts Relay as the server of the folder that follows it.
const serverFlag = "--shells"

// The files of the server in Relay's folder.
const (
	serverSocket = "shells.sock"
	serverLock   = "shells.lock"
)

// The kinds of messages: a byte, before the length and the contents. The first
// each way is a hello: a request, and the answer to it.
const (
	msgHello = 'h'
	// From Relay: what is typed, the size of the view and its colors, and
	// what the user has the shell do.
	msgInput = 'i'
	msgSize  = 's' // from the server too: of the frames after it
	msgTheme = 't'
	msgClear = 'c'
	msgEnd   = 'k'
	// From the server: what brings the pane to what the shell's terminal
	// shows, and what happened in it.
	msgFrame = 'f'
	msgEvent = 'e'
)

// request is what a connection begins with.
type request struct {
	// Do is "open", for a new shell, "attach", to one by its ID, "list", or
	// "stop", to end them all.
	Do string `json:"do"`
	ID string `json:"id,omitempty"`
	// Opener is the ID of the pane whose program opens this one, if any.
	Opener string `json:"opener,omitempty"`
	// Path and Args are of the shell. Env adds to the server's environment.
	Path       string   `json:"path,omitempty"`
	Args       []string `json:"args,omitempty"`
	Dir        string   `json:"dir,omitempty"`
	Env        []string `json:"env,omitempty"`
	Scrollback int      `json:"scrollback,omitempty"`
}

// answer is the server's to it.
type answer struct {
	Error string `json:"error,omitempty"`
	// PID is the server's.
	PID    int          `json:"pid,omitempty"`
	Shells []shellState `json:"shells,omitempty"`
}

// shellState is what the server knows of a shell.
type shellState struct {
	ID     string `json:"id"`
	Opener string `json:"opener,omitempty"`
	// TTY is the device of its terminal.
	TTY      int32                    `json:"tty"`
	Dir      string                   `json:"dir,omitempty"`
	Title    string                   `json:"title,omitempty"`
	Status   terminal.ShellStatus     `json:"status"`
	Programs []terminal.ProgramStatus `json:"programs,omitempty"`
	// Started is when its command began, zero at a prompt, and Took how long
	// the last one ran.
	Started time.Time     `json:"started,omitzero"`
	Took    time.Duration `json:"took,omitempty"`
	// Missed is whether that ended while no pane showed it.
	Missed bool `json:"missed,omitempty"`
	// Shown is whether a pane does.
	Shown bool `json:"shown,omitempty"`
}

// event is what happened in a shell's terminal.
type event struct {
	// Kind is "title", "dir", "bell", "notify", "status", "programs" or
	// "exit".
	Kind     string                   `json:"kind"`
	Text     string                   `json:"text,omitempty"`
	Body     string                   `json:"body,omitempty"`
	At       time.Time                `json:"at,omitzero"`
	Status   terminal.ShellStatus     `json:"status,omitzero"`
	Programs []terminal.ProgramStatus `json:"programs,omitempty"`
}

// gridSize is the size of a terminal in cells, and of a cell in pixels.
type gridSize struct {
	Cols  int `json:"cols"`
	Rows  int `json:"rows"`
	CellW int `json:"cellW,omitempty"`
	CellH int `json:"cellH,omitempty"`
}

// writeMessage writes a message to w at once.
func writeMessage(w io.Writer, kind byte, data []byte) error {
	out := make([]byte, 5, 5+len(data))
	out[0] = kind
	binary.BigEndian.PutUint32(out[1:], uint32(len(data)))
	_, err := w.Write(append(out, data...))
	return err
}

func writeJSON(w io.Writer, kind byte, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeMessage(w, kind, data)
}

func readMessage(r *bufio.Reader) (kind byte, data []byte, err error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n > 1<<30 {
		return 0, nil, errors.New("a message too long")
	}
	data = make([]byte, n)
	_, err = io.ReadFull(r, data)
	return head[0], data, err
}

// server is the one that runs in this process.
type server struct {
	dir string
	// l takes the panes' connections, until the server stops.
	l  net.Listener
	mu sync.Mutex
	// shells are by their IDs. closed is whether it takes no more.
	shells map[string]*heldShell
	closed bool
	// opening are the requests being answered.
	opening int
}

// heldShell is a shell that the server keeps, with its terminal.
type heldShell struct {
	server *server
	pty    *pty
	term   *terminal.Terminal
	// parsed is whether the terminal has what was read last.
	unparsed bool

	mu    sync.Mutex
	state shellState
	views map[*shellView]bool
	ended bool
}

// shellView is a pane of Relay connected to a shell.
type shellView struct {
	conn net.Conn
	mu   sync.Mutex
	// events are those to tell it.
	events []event
	// wake has it look what is new, and gone closes with the connection.
	wake chan struct{}
	gone chan struct{}
	once sync.Once
}

//go:embed shell/zshenv
var zshIntegration []byte

// runServer is the server of the folder dir until it has nothing to do.
func runServer(dir string) error {
	// One at a time: the lock goes with the process.
	lock, err := os.OpenFile(filepath.Join(dir, serverLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil // another runs
	}
	if err := terminal.Load(); err != nil {
		return err
	}
	l, err := listenAt(filepath.Join(dir, serverSocket))
	if err != nil {
		return err
	}
	v := &server{dir: dir, l: l, shells: map[string]*heldShell{}}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	go func() {
		<-stop
		v.stop()
	}()
	go func() {
		for {
			time.Sleep(5 * time.Second)
			if v.idle() {
				v.stop()
				return
			}
		}
	}()
	v.serve()
	v.stop()
	time.Sleep(200 * time.Millisecond) // for the programs to be hung up
	return nil
}

// listenAt listens at a socket that only the user may connect to.
func listenAt(path string) (net.Listener, error) {
	_ = os.Remove(path) // of one that was killed
	old := unix.Umask(0o077)
	defer unix.Umask(old)
	return net.Listen("unix", path)
}

// idle is whether the server has nothing left to do, and then takes no more.
func (v *server) idle() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = v.closed || len(v.shells) == 0 && v.opening == 0
	return v.closed
}

// stop hangs all the shells up and ends the server.
func (v *server) stop() {
	v.l.Close()
	v.mu.Lock()
	v.closed = true
	shells := make([]*heldShell, 0, len(v.shells))
	for _, h := range v.shells {
		shells = append(shells, h)
	}
	v.mu.Unlock()
	for _, h := range shells {
		h.pty.Close()
	}
}

func (v *server) serve() {
	for {
		conn, err := v.l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			if err := v.answer(conn); err != nil && !errors.Is(err, io.EOF) {
				log.Print(err)
			}
		}()
	}
}

// answer answers the request that conn begins with, and serves the pane.
func (v *server) answer(conn net.Conn) error {
	in := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	kind, data, err := readMessage(in)
	if err != nil {
		return err
	}
	_ = conn.SetReadDeadline(time.Time{})
	var q request
	if kind != msgHello || json.Unmarshal(data, &q) != nil {
		return errors.New("not a request")
	}
	refuse := func(why string) error { return writeJSON(conn, msgHello, answer{Error: why}) }

	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return nil // Relay starts another
	}
	v.opening++
	v.mu.Unlock()
	h, err := v.find(q)
	v.mu.Lock()
	v.opening--
	v.mu.Unlock()
	switch {
	case q.Do == "stop":
		v.stop()
		return writeJSON(conn, msgHello, answer{PID: os.Getpid()})
	case q.Do == "list":
		return writeJSON(conn, msgHello, answer{PID: os.Getpid(), Shells: v.states()})
	case err != nil:
		return refuse(err.Error())
	}

	view := &shellView{conn: conn, wake: make(chan struct{}, 1), gone: make(chan struct{})}
	h.mu.Lock()
	if h.ended {
		h.mu.Unlock()
		return refuse("the shell ended")
	}
	h.state.Shown = len(h.views) > 0
	state := h.state
	h.state.Missed = false
	h.views[view] = true
	h.mu.Unlock()
	defer func() {
		view.close()
		h.mu.Lock()
		delete(h.views, view)
		h.mu.Unlock()
	}()
	if err := writeJSON(conn, msgHello, answer{PID: os.Getpid(), Shells: []shellState{state}}); err != nil {
		return err
	}
	go view.show(h)
	return h.obey(in)
}

// find is the shell that q asks for, a new one if it says so.
func (v *server) find(q request) (*heldShell, error) {
	switch q.Do {
	case "open":
		return v.open(q)
	case "attach":
		v.mu.Lock()
		defer v.mu.Unlock()
		if h := v.shells[q.ID]; h != nil {
			return h, nil
		}
		return nil, errors.New("no such shell")
	}
	return nil, errors.New("no such request")
}

func (v *server) states() []shellState {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []shellState
	for _, h := range v.shells {
		h.mu.Lock()
		state := h.state
		state.Shown = len(h.views) > 0
		h.mu.Unlock()
		out = append(out, state)
	}
	slices.SortFunc(out, func(a, b shellState) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// open starts a shell.
func (v *server) open(q request) (*heldShell, error) {
	if q.ID == "" || q.Path == "" || len(q.Args) == 0 {
		return nil, errors.New("a request without a shell")
	}
	env := shellEnvironment(os.Environ(), q.Env)
	zsh := filepath.Base(q.Path) == "zsh"
	if zsh {
		dir := filepath.Join(v.dir, "zsh")
		if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, ".zshenv"), zshIntegration, 0o600)); err != nil {
			return nil, err
		}
		env = zshEnvironment(env, dir)
	}
	h := &heldShell{server: v, views: map[*shellView]bool{}, state: shellState{ID: q.ID, Opener: q.Opener, Dir: q.Dir}}
	p, err := startPTY(q.Path, q.Args, q.Dir, env, 80, 24)
	if err != nil {
		return nil, err
	}
	h.pty = p
	h.state.TTY = p.device()
	// Until the terminal is made, its callbacks wait.
	h.mu.Lock()
	h.term, err = terminal.New(terminal.Options{
		Conn: heldConn{h}, ShellIntegration: zsh, Scrollback: q.Scrollback, NoExitMessage: true, ClipboardRead: terminal.ClipboardForward,
		OnTitle: func(title string) {
			h.tell(event{Kind: "title", Text: title}, func(st *shellState) { st.Title = title })
		},
		OnDirChange: func(dir string) {
			h.tell(event{Kind: "dir", Text: dir}, func(st *shellState) { st.Dir = dir })
		},
		OnBell:   func() { h.tell(event{Kind: "bell"}, nil) },
		OnNotify: func(title, body string) { h.tell(event{Kind: "notify", Text: title, Body: body}, nil) },
		OnProgramStatus: func(all []terminal.ProgramStatus) {
			h.tell(event{Kind: "programs", Programs: all}, func(st *shellState) { st.Programs = all })
		},
		OnShellStatus: func(status terminal.ShellStatus) {
			at := time.Now()
			h.tell(event{Kind: "status", Status: status, At: at}, func(st *shellState) {
				st.Status = status
				switch {
				case status.Phase == terminal.ShellRunning:
					st.Started, st.Took = at, 0
				case !st.Started.IsZero():
					st.Took = at.Sub(st.Started)
					st.Started = time.Time{}
					st.Missed = len(h.views) == 0
				}
			})
		},
		OnExit: func(int) { h.end() },
	})
	h.mu.Unlock()
	if err != nil {
		p.Close()
		go func() { _, _ = io.Copy(io.Discard, p) }()
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed || v.shells[q.ID] != nil {
		p.Close()
		return nil, errors.New("the server is ending")
	}
	h.mu.Lock()
	if !h.ended {
		v.shells[q.ID] = h
	}
	h.mu.Unlock()
	return h, nil
}

// shellEnvironment is env with the variables of a terminal, and those of more.
func shellEnvironment(env, more []string) []string {
	env = slices.Clone(env)
	set := func(kv string) {
		name, _, _ := strings.Cut(kv, "=")
		env = append(slices.DeleteFunc(env, func(e string) bool { return strings.HasPrefix(e, name+"=") }), kv)
	}
	set("TERM=xterm-256color")
	set("COLORTERM=truecolor")
	if !slices.ContainsFunc(env, func(e string) bool {
		name, value, _ := strings.Cut(e, "=")
		return value != "" && (name == "LANG" || name == "LC_ALL" || name == "LC_CTYPE")
	}) {
		set("LANG=en_US.UTF-8")
	}
	for _, kv := range more {
		set(kv)
	}
	return env
}

// zshEnvironment is env for a zsh to read the integration in dir first, which
// puts the user's own folder of startup files back.
func zshEnvironment(env []string, dir string) []string {
	var out []string
	for _, e := range env {
		if own, ok := strings.CutPrefix(e, "ZDOTDIR="); ok {
			out = append(out, "MYGO_TERMINAL_ZDOTDIR="+own)
		} else if !strings.HasPrefix(e, "MYGO_TERMINAL_ZDOTDIR=") {
			out = append(out, e)
		}
	}
	return append(out, "ZDOTDIR="+dir)
}

// heldConn is a shell's pseudo-terminal as its terminal reads it. A read tells
// that the terminal is done with what the last one gave.
type heldConn struct{ h *heldShell }

func (c heldConn) Read(b []byte) (int, error) {
	if c.h.unparsed {
		c.h.unparsed = false
		c.h.changed()
	}
	n, err := c.h.pty.Read(b)
	c.h.unparsed = n > 0
	return n, err
}

func (c heldConn) Write(b []byte) (int, error) { return c.h.pty.Write(b) }
func (c heldConn) Close() error                { return c.h.pty.Close() }

func (c heldConn) ResizePixels(cols, rows, cellW, cellH int) error {
	c.h.pty.resize(cols, rows, cols*cellW, rows*cellH)
	return nil
}

// changed has the panes look at what the terminal shows.
func (h *heldShell) changed() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for view := range h.views {
		view.look()
	}
}

// tell takes what happened into the state, and tells the panes.
func (h *heldShell) tell(e event, take func(st *shellState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if take != nil {
		take(&h.state)
	}
	for view := range h.views {
		view.mu.Lock()
		view.events = append(view.events, e)
		view.mu.Unlock()
		view.look()
	}
}

// end lets the shell go, whose program ended.
func (h *heldShell) end() {
	h.tell(event{Kind: "exit"}, nil)
	h.mu.Lock()
	h.ended = true
	id, term := h.state.ID, h.term
	h.mu.Unlock()
	h.server.mu.Lock()
	if h.server.shells[id] == h {
		delete(h.server.shells, id)
	}
	h.server.mu.Unlock()
	// The panes read the end of it still.
	time.AfterFunc(2*time.Second, func() { term.Close() })
}

// obey does what a pane says until its connection ends, which the shell
// outlives.
func (h *heldShell) obey(in *bufio.Reader) error {
	for {
		kind, data, err := readMessage(in)
		if err != nil {
			return nil
		}
		switch kind {
		case msgInput:
			h.term.Send(data)
		case msgSize:
			var size gridSize
			if json.Unmarshal(data, &size) == nil && size.Cols > 0 && size.Rows > 0 {
				h.term.ResizePixels(size.Cols, size.Rows, size.CellW, size.CellH)
				h.changed()
			}
		case msgTheme:
			var colors []string
			if json.Unmarshal(data, &colors) == nil {
				h.term.UseTheme(themeOf(colors))
				h.changed()
			}
		case msgClear:
			h.term.ClearScreen()
			h.changed()
		case msgEnd:
			h.pty.Close()
		}
	}
}

func (v *shellView) look() {
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

func (v *shellView) close() {
	v.once.Do(func() {
		close(v.gone)
		v.conn.Close()
	})
}

// frameGap is the least time between two frames of a pane.
const frameGap = 8 * time.Millisecond

// show sends the pane what the terminal shows, as it changes, and after each
// frame what happened before it. A pane that no longer takes it may have said
// something last, as that the shell is to end: obey reads on.
func (v *shellView) show(h *heldShell) {
	mirror, err := h.term.NewMirror()
	if err != nil {
		v.close()
		return
	}
	defer mirror.Close()
	var shown gridSize
	for {
		v.mu.Lock()
		events := v.events
		v.events = nil
		v.mu.Unlock()
		cols, rows := h.term.Size()
		frame, due := mirror.Frame()
		if c, r := h.term.Size(); c != cols || r != rows {
			mirror.Reset() // which size it is of, nobody can tell
			frame, due = nil, true
		}
		if size := (gridSize{Cols: cols, Rows: rows}); size != shown && !due {
			shown = size
			if writeJSON(v.conn, msgSize, size) != nil {
				return
			}
		}
		if len(frame) > 0 && writeMessage(v.conn, msgFrame, frame) != nil {
			return
		}
		for _, e := range events {
			if writeJSON(v.conn, msgEvent, e) != nil {
				return
			}
			if e.Kind == "exit" {
				v.close()
				return
			}
		}
		if due {
			v.look()
		}
		select {
		case <-v.gone:
			return
		case <-time.After(frameGap):
		}
		select {
		case <-v.gone:
			return
		case <-v.wake:
		}
	}
}

// colorsOf writes the colors of t, "" for those it has none of.
func colorsOf(t *terminal.Theme) []string {
	var out []string
	for _, c := range themeColors(t) {
		if *c == (s.Color{}) {
			out = append(out, "")
		} else {
			out = append(out, hexOf(*c))
		}
	}
	return out
}

func themeOf(colors []string) *terminal.Theme {
	t := &terminal.Theme{}
	for i, c := range themeColors(t) {
		if i < len(colors) && len(colors[i]) == len("#rrggbbaa") {
			*c = s.Hex(colors[i])
		}
	}
	return t
}

func themeColors(t *terminal.Theme) []*s.Color {
	out := []*s.Color{
		&t.Foreground, &t.Background, &t.Cursor, &t.CursorText, &t.Selection, &t.SelectionText,
		&t.Search, &t.SearchText, &t.SearchSelected, &t.SearchSelectedText,
	}
	for i := range t.Palette {
		out = append(out, &t.Palette[i])
	}
	return out
}
