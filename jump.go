package main

import (
	"io"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
)

// jump scrolls p to the prompt before the first row it shows, or to the one
// after it, past the last of which is the end. It beeps where there is none.
func (w *window) jump(p *pane, forward bool) {
	view := p.term.Viewport()
	if view.Alt {
		mygo.Shell.Beep()
		return
	}
	row, ok := promptBeside(p.promptRows(), view.Top, forward)
	switch {
	case ok:
		p.term.ScrollToRow(row)
	case forward && !view.AtBottom:
		p.term.ScrollToBottom()
	default:
		mygo.Shell.Beep()
	}
}

// promptBeside is the last of rows before top, or the first after it.
func promptBeside(rows []int, top int, forward bool) (row int, ok bool) {
	for _, r := range rows {
		if forward && r > top {
			return r, true
		}
		if !forward && r < top {
			row, ok = r, true
		}
	}
	return row, ok
}

// quiet is a connection that nothing comes from until it closes.
type quiet struct{ *io.PipeReader }

func (quiet) Write(b []byte) (int, error) { return len(b), nil }

// promptRows are the rows that prompts start on, as Viewport counts them. The
// terminal keeps them to itself: a second one, of the same size, is drawn
// what this one shows, up to each mark, and tells the row it is on.
func (p *pane) promptRows() []int {
	frame, cols, rows := p.frame()
	if frame == "" {
		return nil
	}
	r, end := io.Pipe()
	defer end.Close()
	// Its scrollback holds more than p's ever does, for no row to go.
	twin, err := terminal.New(terminal.Options{Conn: quiet{r}, ShellIntegration: true, Scrollback: 1 << 32, ImageLimit: -1, NoClipboardWrite: true})
	if err != nil {
		return nil
	}
	defer twin.Close()
	twin.Resize(cols, rows)
	var out []int
	from := 0
	for _, m := range promptStart.FindAllStringIndex(frame, -1) {
		twin.Feed([]byte(frame[from:m[1]]))
		from = m[1]
		row, _ := twin.CursorRow()
		out = append(out, row)
	}
	return out
}

// frame is all that p's terminal shows, its scrollback too, with the marks of
// the prompts, and its size. "" when a full-screen program has it.
func (p *pane) frame() (frame string, cols, rows int) {
	view := p.term.Viewport()
	if view.Alt {
		return "", 0, 0
	}
	// Of what the terminal gives, only a Mirror's frame has the marks of
	// the prompts.
	m, err := p.term.NewMirror()
	if err != nil {
		return "", 0, 0
	}
	defer m.Close()
	data, due := m.Frame()
	for range 10 {
		if !due {
			break
		}
		time.Sleep(5 * time.Millisecond) // a program is amid drawing
		data, due = m.Frame()
	}
	// The frame leaves the terminal at its end, and takes the record of what
	// changed from the view, which a new theme has read everything again.
	if !view.AtBottom {
		p.term.ScrollToRow(view.Top)
	}
	light, dark := themes(current)
	sameLight, sameDark := *light, *dark
	p.term.SetTheme(&sameLight, &sameDark)
	return string(data), view.Cols, view.Rows
}
