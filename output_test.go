package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
)

// silent is a connection that nothing comes from.
type silent struct{ *io.PipeReader }

func (silent) Write(p []byte) (int, error) { return len(p), nil }

func TestOutput(t *testing.T) {
	const (
		prompt = "\r\x1b]133;A;cl=line;redraw=1\a~ % \x1b]133;B\a"
		enter  = "\r\n\x1b]133;C\a"
		done   = "\x1b]133;D;0\a"
		empty  = "\r\n\x1b]133;D\a"
	)
	// zsh's end of output without a newline, 20 columns wide.
	noEnd := "\x1b[1m\x1b[7m%\x1b[27m\x1b[1m\x1b[0m" + strings.Repeat(" ", 19) + "\r \r"
	ran := func(command, output string) string { return prompt + command + enter + output + done }
	for _, c := range []struct{ name, fed, want string }{
		{"no command", "Welcome\r\n" + prompt, ""},
		{"unmarked", "$ ls\r\na\r\n$ ", ""},
		{"one", "Welcome\r\n" + ran("ls", "a\r\n\r\n  b\r\n") + prompt, "a\n\n  b"},
		{"the last of two", ran("ls", "a\r\n") + ran("ls", "b\r\n") + prompt, "b"},
		{"typing the next", ran("ls", "a\r\n") + prompt + "echo", "a"},
		{"completions", ran("ls", "a\r\n") + prompt + "l\r\nls  ln\x1b[A", "a"},
		{"no results told", strings.ReplaceAll(ran("ls", "a\r\n"), done, "") + prompt, "a"},
		{"silent since", ran("ls", "a\r\n") + ran("cd", "") + prompt + empty + prompt, "a"},
		{"only silent", "Welcome\r\n" + ran("cd", "") + prompt, ""},
		{"running", ran("ls", "a\r\n") + prompt + "make" + enter + "one\r\ntwo", "one\ntwo"},
		{"running, silent", ran("ls", "a\r\n") + prompt + "make" + enter, "a"},
		{"cleared while running", ran("ls", "a\r\n") + prompt + "make" + enter + "\x1b[H\x1b[2J\x1b[3Jone\r\n", "one"},
		{"cleared, then ended", prompt + "make" + enter + "\x1b[H\x1b[2J\x1b[3Jone\r\n" + done + prompt, "one"},
		{"colors and links", ran("ls", "\x1b[1;31ma\x1b[0m \x1b]8;;https://a.b\x1b\\link\x1b]8;;\x1b\\\r\n") + prompt, "a link"},
		{"wrapped", ran("ls", strings.Repeat("0123456789", 5)+"\r\nb\r\n") + prompt, strings.Repeat("0123456789", 5) + "\nb"},
		{"wrapped wide", ran("ls", "x"+strings.Repeat("界", 15)+"\r\n") + prompt, "x" + strings.Repeat("界", 15)},
		{"a wrapped command", ran("echo "+strings.Repeat("a", 30), "a\r\n") + prompt, "a"},
		{"a wrapped wide command", ran("echo 1"+strings.Repeat("界", 20), "") + prompt, ""},
		{"no newline", ran("printf", "a\r\nb"+noEnd) + prompt, "a\nb"},
		{"no newline, a wide prompt", ran("printf", "a"+noEnd) + strings.Replace(prompt, "~", "界", 1), "a"},
		{"a percent", ran("echo", "100%\r\n") + prompt, "100%"},
		{"a prompt of two lines", ran("ls", "a\r\n") + "\r\x1b]133;A\a~/dev\r\n\x1b]133;P;k=s\a% \x1b]133;B\a", "a"},
		{"scrolled off", ran("seq", strings.Repeat("1\r\n", 100)) + prompt, strings.TrimSpace(strings.Repeat("1\n", 100))},
		{"full screen", ran("ls", "a\r\n") + prompt + "vim" + enter + "\x1b[?1049h~", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, w := io.Pipe()
			defer w.Close()
			term, err := terminal.New(terminal.Options{Conn: silent{r}, ShellIntegration: true})
			if err != nil {
				t.Fatal(err)
			}
			defer term.Close()
			term.Resize(20, 10)
			term.Feed([]byte(c.fed))
			if got := (&pane{term: term}).output(); got != c.want {
				t.Errorf("got %q, not %q", got, c.want)
			}
		})
	}
}

func TestCopyOutput(t *testing.T) {
	setup := t.TempDir() // not the user's own
	write(t, filepath.Join(setup, ".zshrc"), "unset HISTFILE\n")
	t.Setenv("ZDOTDIR", setup)
	o := open(t, nil)
	first := o.tabs.Peek()[0].focus.Peek()
	o.until("the terminal's focus", first.view.Focused)
	current.Shell = "/bin/zsh"
	o.restartPane(first)
	p := o.tabs.Peek()[0].focus.Peek()
	idle := func() bool { return p.term.ShellStatus().Phase == terminal.ShellIdle }
	o.until("a prompt", func() bool { return p != first && idle() && strings.TrimSpace(p.term.Text()) != "" })

	p.term.Send([]byte("seq 1 200; printf end\r"))
	o.until("the output", func() bool { return idle() && strings.Contains(p.term.Text(), "200\nend") })
	o.until("the next prompt", func() bool { return !strings.HasSuffix(strings.TrimSpace(p.term.Text()), "end%") })

	p.term.ScrollToRow(5)
	o.copyOutput(p)
	if got := o.tt.Clipboard(); !strings.HasPrefix(got, "1\n2\n") || !strings.HasSuffix(got, "\n199\n200\nend") {
		t.Errorf("copied %q", got)
	}
	if v := p.term.Viewport(); v.Top != 5 {
		t.Errorf("scrolled to %d", v.Top)
	}
	p.term.ScrollToBottom()

	// What changed just before still shows, as it does without a copy.
	shows := func(text string, copied bool) []byte {
		p.term.Feed([]byte("\x1b[?25l\x1b[2;1H" + strings.Repeat(text+"\r\n", 3)))
		if copied {
			o.copyOutput(p)
		}
		for range 5 {
			o.tt.Frame()
		}
		// The terminal alone: the flames beside it move.
		im, b := o.tt.Image(), p.view.Bounds()
		scale := float32(im.Bounds().Dx()) / 1100
		var out []byte
		for y := int(b.Y * scale); y < int((b.Y+b.H)*scale); y++ {
			out = append(out, im.Pix[im.PixOffset(int(b.X*scale), y):im.PixOffset(int((b.X+b.W)*scale), y)]...)
		}
		return out
	}
	want := shows("AAAA", false)
	if bytes.Equal(shows("BBBB", false), want) {
		t.Fatal("the text does not show")
	}
	if !bytes.Equal(shows("AAAA", true), want) {
		t.Error("the terminal shows what was there before")
	}
}
