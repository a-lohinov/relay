package main

import (
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
)

// copyOutput copies what the last command that printed something in p
// printed, a running one's so far, or beeps when it can't tell: the shell
// must mark its prompts, as zsh does in Relay.
func (w *window) copyOutput(p *pane) {
	text := p.output()
	if text == "" {
		mygo.Shell.Beep()
		return
	}
	w.c.WriteClipboard(text)
	w.c.Announce("Copied last output")
}

// output is the text that copyOutput copies, or "".
func (p *pane) output() string {
	st, view := p.term.ShellStatus(), p.term.Viewport()
	running := st.Phase == terminal.ShellRunning
	if view.Alt {
		return ""
	}
	// Of what the terminal gives, only a Mirror's frame has the marks of
	// the prompts.
	m, err := p.term.NewMirror()
	if err != nil {
		return ""
	}
	defer m.Close()
	frame, due := m.Frame()
	for range 10 {
		if !due {
			break
		}
		time.Sleep(5 * time.Millisecond) // a program is amid drawing
		frame, due = m.Frame()
	}
	// The frame leaves the terminal at its end, and takes the record of what
	// changed from the view, which a new theme has read everything again.
	if !view.AtBottom {
		p.term.ScrollToRow(view.Top)
	}
	light, dark := themes(current)
	sameLight, sameDark := *light, *dark
	p.term.SetTheme(&sameLight, &sameDark)
	return lastOutput(string(frame), running, running || st.HasExitCode)
}

var (
	// promptMark is a mark of a Mirror's frame: A before a row of a prompt,
	// or P after the text of one that a wide character starts, then D at
	// the row's end. Those with k=c are of a prompt's further rows.
	promptMark = regexp.MustCompile(`\x1b\]133;([APD])([^\a]*)\a`)
	// noNewline is the mark that zsh puts after output without a newline at
	// its end, and the blanks after it.
	noNewline = regexp.MustCompile(`\x1b\[0;1;7[;:\d]*m[%#]\x1b\[0m +`)
	escapes   = regexp.MustCompile(`(?s)\x1b(?:\[[0-?]*[ -/]*[@-~]|[\]_P^X].*?(?:\x1b\\|\a))`)
)

// lastOutput returns the last text between the prompts of a Mirror's frame.
// What follows the last prompt is output only while a command is running:
// zsh lists completions there. ran is whether a command is known to have run.
func lastOutput(frame string, running, ran bool) string {
	var parts []string
	prompts, from, inside := 0, 0, false
	for _, m := range promptMark.FindAllStringSubmatchIndex(frame, -1) {
		kind, further := frame[m[2]:m[3]], strings.Contains(frame[m[4]:m[5]], "k=c")
		if kind == "D" {
			from, inside = m[1], false
			continue
		}
		if !further {
			prompts++
		}
		if !inside && !(kind == "P" && further) { // whose text is the prompt's
			parts = append(parts, beforePrompt(frame[from:m[0]], kind == "P"))
		}
		inside = true
	}
	first := 1 // the prompt that waits for a command
	if running {
		first = 0
		if !inside {
			parts = append(parts, plain(frame[from:]))
		}
	}
	// What is over the first prompt is from before any command, unless the
	// command's own prompt is gone: cleared, or past the scrollback.
	if (prompts > first || !ran) && len(parts) > 0 {
		parts = parts[1:]
	}
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.TrimSpace(parts[i]) != "" {
			return parts[i]
		}
	}
	return ""
}

// beforePrompt is the text of the output in part, without zsh's mark at its
// end. The prompt's first text is after it when wide.
func beforePrompt(part string, wide bool) string {
	if all := noNewline.FindAllStringIndex(part, -1); len(all) > 0 {
		end := all[len(all)-1]
		if wide || strings.TrimSpace(plain(part[end[1]:])) == "" {
			part = part[:end[0]]
		}
	}
	return plain(part)
}

// plain is the text of rows of a Mirror's frame, without the blanks at the
// ends of the lines and the empty lines at its end.
func plain(rows string) string {
	text := strings.ReplaceAll(escapes.ReplaceAllString(rows, ""), "\r\n", "\n")
	text = strings.ReplaceAll(text, " \r", "") // wraps a row into the next
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	// The end of the prompt's row comes before the first.
	return strings.TrimRight(strings.TrimPrefix(strings.Join(lines, "\n"), "\n"), "\n")
}
