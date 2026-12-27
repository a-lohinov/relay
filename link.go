package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"

	"relay/modules/settings"
)

// link connects a pane's terminal to a shell that the server keeps (see
// server.go). The terminal reads the server's frames from it, and writes it
// what the user types.
type link struct {
	id   string
	conn net.Conn
	in   *bufio.Reader
	// first is what the server knew of the shell as the pane connected.
	first shellState
	// term is the pane's terminal, once ready closed, and on takes what
	// happens in the shell's.
	term  *terminal.Terminal
	ready chan struct{}
	on    func(event)
	// rest is what of a frame is still to be read.
	rest []byte

	out sync.Mutex // held to write

	mu     sync.Mutex
	status terminal.ShellStatus
	// exited is whether the shell ended, left whether the pane left it, and lost
	// whether the connection ended with neither side meaning it to.
	exited, left, lost bool
	// size and theme are what the view asks for, to be sent in a moment, as
	// waiting tells: a window being resized asks many times.
	size    *gridSize
	theme   []string
	waiting bool
	sent    time.Time
}

// newKey makes the ID of a pane, which nobody can guess.
func newKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func hexOf(c s.Color) string { return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A) }

// keeps is whether programs go on once Relay quits, as v has it: their tabs
// must come back.
func keeps(v settings.Values) bool { return v.KeepRunning && v.RestoreTabs }

// serverDir is the folder of the server's files.
func serverDir() string {
	dir, _ := mygo.App.Path(mygo.PathUserData)
	return dir
}

// callServer sends q to the server, and starts one when none runs and start is
// set. The connection stays open for a pane.
func callServer(q request, start bool) (net.Conn, *bufio.Reader, answer, error) {
	path := filepath.Join(serverDir(), serverSocket)
	try := func() (net.Conn, *bufio.Reader, answer, error) {
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err != nil {
			return nil, nil, answer{}, err
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		in := bufio.NewReaderSize(conn, 64<<10)
		var a answer
		err = writeJSON(conn, msgHello, q)
		if err == nil {
			var kind byte
			var data []byte
			if kind, data, err = readMessage(in); err == nil {
				err = json.Unmarshal(data, &a)
			}
			if err == nil && kind != msgHello {
				err = errors.New("not an answer")
			}
		}
		if err != nil {
			conn.Close()
			return nil, nil, answer{}, err
		}
		_ = conn.SetDeadline(time.Time{})
		if a.Error != "" {
			conn.Close()
			return nil, nil, a, refused(a.Error)
		}
		return conn, in, a, nil
	}
	conn, in, a, err := try()
	if _, no := errors.AsType[refused](err); err == nil || no || !start {
		return conn, in, a, err
	}
	starting.Lock()
	defer starting.Unlock()
	if conn, in, a, err = try(); err == nil { // another call started it
		return conn, in, a, nil
	}
	if time.Since(startFailed) < time.Minute {
		return nil, nil, a, err // panes are not to wait again
	}
	if err := startServer(); err != nil {
		return nil, nil, a, err
	}
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(15 * time.Millisecond) {
		conn, in, a, err = try()
		if _, no := errors.AsType[refused](err); err == nil || no {
			return conn, in, a, err
		}
	}
	startFailed = time.Now()
	return conn, in, a, err
}

// starting is held to start the server, and startFailed is when that last did.
var (
	starting    sync.Mutex
	startFailed time.Time
)

// refused is the server's own error, which another try doesn't change.
type refused string

func (e refused) Error() string { return string(e) }

// serverPID is the process of the server that the panes are connected to.
var serverPID atomic.Int64

// startServer starts the server in a process that Relay's end leaves alone.
// Tests have their own.
var startServer = func() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, serverFlag, serverDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// connect sends q, to open a shell or attach to one, and returns the link to
// it.
func connect(q request) (*link, error) {
	conn, in, a, err := callServer(q, q.Do == "open")
	if err != nil {
		return nil, err
	}
	if len(a.Shells) != 1 {
		conn.Close()
		return nil, errors.New("the server has no shell")
	}
	serverPID.Store(int64(a.PID))
	return &link{id: q.ID, conn: conn, in: in, first: a.Shells[0], status: a.Shells[0].Status, ready: make(chan struct{})}, nil
}

// Read is for the terminal: the frames, one after the other. What else the
// server says is done in its place between them.
func (l *link) Read(b []byte) (int, error) {
	<-l.ready
	for len(l.rest) == 0 {
		kind, data, err := readMessage(l.in)
		if err != nil {
			l.mu.Lock()
			l.lost = !l.exited && !l.left
			l.mu.Unlock()
			return 0, io.EOF
		}
		switch kind {
		case msgFrame:
			l.rest = data
		case msgSize:
			var size gridSize
			if json.Unmarshal(data, &size) == nil {
				l.term.Resize(size.Cols, size.Rows)
			}
		case msgEvent:
			var e event
			if json.Unmarshal(data, &e) != nil {
				continue
			}
			l.mu.Lock()
			switch e.Kind {
			case "status":
				l.status = e.Status
			case "exit":
				l.exited = true
			}
			l.mu.Unlock()
			l.on(e)
		}
	}
	n := copy(b, l.rest)
	l.rest = l.rest[n:]
	return n, nil
}

func (l *link) send(kind byte, data []byte) error {
	l.out.Lock()
	defer l.out.Unlock()
	return writeMessage(l.conn, kind, data)
}

func (l *link) Write(b []byte) (int, error) {
	if err := l.send(msgInput, b); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Close leaves the shell to the server.
func (l *link) Close() error {
	l.mu.Lock()
	l.left = true
	l.mu.Unlock()
	return l.conn.Close()
}

// end ends the shell and what runs in it.
func (l *link) end() { _ = l.send(msgEnd, nil) }

// clear clears the shell's terminal, which the next frame shows.
func (l *link) clear() { go func() { _ = l.send(msgClear, nil) }() }

func (l *link) isLost() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lost
}

func (l *link) shellStatus() terminal.ShellStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

// ResizePixels and UseTheme are what the view tells of itself, on the main
// thread, which must not wait.
func (l *link) ResizePixels(cols, rows, cellW, cellH int) error {
	l.asks(func() { l.size = &gridSize{cols, rows, cellW, cellH} })
	return nil
}

func (l *link) UseTheme(t *terminal.Theme) error {
	l.asks(func() { l.theme = colorsOf(t) })
	return nil
}

// resizeGap is the least time between two sizes sent: with each the server
// draws the whole terminal anew.
const resizeGap = 60 * time.Millisecond

func (l *link) asks(what func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	what()
	if l.waiting {
		return
	}
	l.waiting = true
	time.AfterFunc(max(resizeGap-time.Since(l.sent), 0), func() {
		l.mu.Lock()
		size, theme := l.size, l.theme
		l.size, l.theme, l.waiting, l.sent = nil, nil, false, time.Now()
		l.mu.Unlock()
		if theme != nil {
			data, _ := json.Marshal(theme)
			_ = l.send(msgTheme, data)
		}
		if size != nil {
			data, _ := json.Marshal(size)
			_ = l.send(msgSize, data)
		}
	})
}
