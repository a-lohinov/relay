package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// pty is a program in a pseudo-terminal: what it writes is read, and what is
// written it reads as typed.
type pty struct {
	master *os.File
	cmd    *exec.Cmd
	// woken ends the wait of the reader, which closes the master, once done
	// closed it.
	wake, woken *os.File
	done        sync.Once
	// closed is since when, for the reader, who lets what still writes go on
	// for a moment.
	closed time.Time
	// exited closes once the program ended, with code.
	exited chan struct{}
	code   int
}

// The ioctls of grantpt, unlockpt and ptsname (sys/ttycom.h).
const (
	ioctlGrant  = 0x20007454
	ioctlUnlock = 0x20007452
	ioctlName   = 0x40807453
)

// startPTY starts the program at path with args, the first of which is what it
// goes by.
func startPTY(path string, args []string, dir string, env []string, cols, rows int) (*pty, error) {
	// A blocking one: Go's poller does not take every pseudo-terminal.
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	master := os.NewFile(uintptr(fd), "/dev/ptmx")
	var name [128]byte
	for _, call := range []struct {
		request uintptr
		arg     unsafe.Pointer
	}{{ioctlGrant, nil}, {ioctlUnlock, nil}, {ioctlName, unsafe.Pointer(&name[0])}} {
		if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), call.request, uintptr(call.arg)); errno != 0 {
			master.Close()
			return nil, errno
		}
	}
	slave, err := os.OpenFile(unix.ByteSliceToString(name[:]), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	defer slave.Close() // the program has its own
	p := &pty{master: master, exited: make(chan struct{})}
	p.resize(cols, rows, 0, 0)
	if p.woken, p.wake, err = os.Pipe(); err != nil {
		master.Close()
		return nil, err
	}
	p.cmd = &exec.Cmd{Path: path, Args: args, Dir: dir, Env: env, Stdin: slave, Stdout: slave, Stderr: slave}
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := p.cmd.Start(); err != nil {
		master.Close()
		p.wake.Close()
		p.woken.Close()
		return nil, err
	}
	go func() {
		err := p.cmd.Wait()
		if e, ok := errors.AsType[*exec.ExitError](err); ok {
			p.code = e.ExitCode()
			if ws, ok := e.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				p.code = 128 + int(ws.Signal())
			}
		}
		close(p.exited)
		// What it wrote last is still to be read. What else has the
		// terminal, as a job in the background, is then hung up.
		time.Sleep(100 * time.Millisecond)
		p.Close()
	}()
	return p, nil
}

// device is that of the terminal, as processes have it.
func (p *pty) device() int32 {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", p.cmd.Process.Pid)
	if err != nil {
		return 0
	}
	return info.Eproc.Tdev
}

// Read gives what the program wrote, and io.EOF once nothing has the terminal
// or it was closed.
func (p *pty) Read(b []byte) (int, error) {
	master, woken := int(p.master.Fd()), int(p.woken.Fd())
	if master < 0 {
		return 0, io.EOF
	}
	for {
		var set unix.FdSet
		set.Zero()
		set.Set(master)
		set.Set(woken)
		_, err := unix.Select(max(master, woken)+1, &set, nil, nil, nil)
		if err == unix.EINTR {
			continue
		}
		if set.IsSet(woken) && p.closed.IsZero() {
			p.closed = time.Now()
		}
		if err == nil && set.IsSet(master) && (p.closed.IsZero() || time.Since(p.closed) < 300*time.Millisecond) {
			if n, err := p.master.Read(b); n > 0 || err == nil && !set.IsSet(woken) {
				return n, nil
			}
		}
		// Only the reader closes what it reads from.
		p.master.Close()
		p.woken.Close()
		return 0, io.EOF
	}
}

func (p *pty) Write(b []byte) (int, error) { return p.master.Write(b) }

// Close hangs the program up: it and what runs in the terminal get SIGHUP as
// the reader closes it.
func (p *pty) Close() error {
	p.done.Do(func() { p.wake.Close() })
	return nil
}

func (p *pty) resize(cols, rows, width, height int) {
	size := func(n int) uint16 { return uint16(max(0, min(n, 0xffff))) }
	conn, err := p.master.SyscallConn()
	if err != nil {
		return
	}
	_ = conn.Control(func(fd uintptr) {
		_ = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Row: size(rows), Col: size(cols), Xpixel: size(width), Ypixel: size(height)})
	})
}
