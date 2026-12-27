package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

// usage is how much of its limits an AI tool has used, as the tool itself
// left it on this Mac: Relay asks no server and reads no credentials.
type usage struct {
	name   string
	icon   *ui.SVG
	limits []limit
	at     time.Time
	// note stands in for the limits when there are none.
	note string
}

// limit is one of a tool's limits, over a time.
type limit struct {
	name   string
	used   float64 // percent
	resets time.Time
}

// now returns the percent used at the time t: none once the limit reset.
func (l limit) now(t time.Time) float64 {
	if !l.resets.IsZero() && !t.Before(l.resets) {
		return 0
	}
	return min(max(l.used, 0), 100)
}

// readUsage returns the tools installed that v shows, with the limits of
// those that have left some.
func readUsage(v settings.Values) []usage {
	if v.HideTools {
		return nil
	}
	var out []usage
	for _, t := range installedTools() {
		if hidden(v, t.name) {
			continue
		}
		var u usage
		if t.read != nil && (t.name != "Claude Code" || v.ClaudeLimits) {
			u, _ = t.read()
		}
		u.name, u.icon = t.name, t.icon()
		if len(u.limits) == 0 {
			switch {
			case t.name == "Claude Code" && !v.ClaudeLimits:
				u.note = "Click to show its limits"
			case t.read != nil:
				u.note = "Limits appear after you use it"
			default:
				u.note = "Doesn’t share its limits"
			}
		}
		out = append(out, u)
	}
	return out
}

// codexUsage reads what Codex notes in the logs of its sessions after each
// answer: the newest note of the sessions used last.
func codexUsage() (usage, bool) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, _ := os.UserHomeDir()
		home = filepath.Join(user, ".codex")
	}
	type session struct {
		path string
		at   time.Time
	}
	var sessions []session
	_ = filepath.WalkDir(filepath.Join(home, "sessions"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			if info, err := d.Info(); err == nil {
				sessions = append(sessions, session{path, info.ModTime()})
			}
		}
		return nil
	})
	slices.SortFunc(sessions, func(a, b session) int { return b.at.Compare(a.at) })
	var last usage
	for _, f := range sessions[:min(len(sessions), 6)] {
		if f.at.Before(last.at) {
			break // nothing newer in it
		}
		if u, ok := codexNote(tail(f.path, 512<<10)); ok && u.at.After(last.at) {
			last = u
		}
	}
	return last, len(last.limits) > 0
}

// codexNote returns the last limits noted in the lines of a log.
func codexNote(log []byte) (usage, bool) {
	type window struct {
		Used    float64 `json:"used_percent"`
		Minutes int     `json:"window_minutes"`
		Resets  int64   `json:"resets_at"`
	}
	lines := bytes.Split(log, []byte("\n"))
	for _, line := range slices.Backward(lines) {
		if !bytes.Contains(line, []byte(`"rate_limits"`)) {
			continue
		}
		var note struct {
			Timestamp time.Time `json:"timestamp"`
			Payload   struct {
				Type   string `json:"type"`
				Limits struct {
					Primary   *window `json:"primary"`
					Secondary *window `json:"secondary"`
				} `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &note) != nil || note.Payload.Type != "token_count" {
			continue
		}
		u := usage{at: note.Timestamp}
		for _, w := range []*window{note.Payload.Limits.Primary, note.Payload.Limits.Secondary} {
			if w != nil {
				u.limits = append(u.limits, limit{limitName(w.Minutes), w.Used, unixTime(w.Resets)})
			}
		}
		if len(u.limits) > 0 {
			return u, true
		}
	}
	return usage{}, false
}

// limitName names a limit after its time.
func limitName(minutes int) string {
	switch {
	case minutes == 7*24*60:
		return "Weekly"
	case minutes >= 24*60:
		return fmt.Sprintf("%d-day", minutes/(24*60))
	case minutes >= 60:
		return fmt.Sprintf("%d-hour", minutes/60)
	}
	return "Current"
}

func unixTime(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

// tail returns the last n bytes of the file at path.
func tail(path string, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > n {
		_, _ = f.Seek(-n, io.SeekEnd)
	}
	data, _ := io.ReadAll(io.LimitReader(f, n))
	return data
}

// claudeLimitsFile is where Claude Code's status line leaves its limits.
func claudeLimitsFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "claude-limits.json")
}

// claudeUsage reads the limits that Claude Code gave its status line.
func claudeUsage() (usage, bool) {
	path := claudeLimitsFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return usage{}, false
	}
	type window struct {
		Used   float64 `json:"used_percentage"`
		Resets float64 `json:"resets_at"`
	}
	var note struct {
		FiveHour *window `json:"five_hour"`
		SevenDay *window `json:"seven_day"`
	}
	if json.Unmarshal(data, &note) != nil {
		return usage{}, false
	}
	var u usage
	if info, err := os.Stat(path); err == nil {
		u.at = info.ModTime()
	}
	if w := note.FiveHour; w != nil {
		u.limits = append(u.limits, limit{"5-hour", w.Used, unixTime(int64(w.Resets))})
	}
	if w := note.SevenDay; w != nil {
		u.limits = append(u.limits, limit{"Weekly", w.Used, unixTime(int64(w.Resets))})
	}
	return u, len(u.limits) > 0
}

// claudeStatusLine is the entry of Claude Code's settings that hands Relay
// the limits, and only them: Claude Code gives them to its status line
// alone.
func claudeStatusLine() string {
	command := "/usr/bin/plutil -extract rate_limits json -o '" + strings.ReplaceAll(claudeLimitsFile(), "'", `'\''`) + "' - >/dev/null 2>&1; true"
	quoted, _ := json.Marshal(command)
	return `"statusLine": {"type": "command", "command": ` + string(quoted) + `}`
}

// claudeSettingsFile is the user's settings of Claude Code.
func claudeSettingsFile() string {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, "settings.json")
}

// connectClaude adds Relay's status line to the settings of Claude Code, or
// takes it out. The rest of the file stays as the user wrote it, and a
// status line of their own is theirs to keep.
func connectClaude(on bool) error {
	path := claudeSettingsFile()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if !on {
			return nil
		}
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			return errors.New("Claude Code isn’t set up on this Mac. Run it once, then try again.")
		}
		data = []byte("{}\n")
	} else if err != nil {
		return err
	}
	changed, err := withStatusLine(data, claudeStatusLine(), on)
	if err != nil || bytes.Equal(changed, data) {
		return err
	}
	if on {
		if dir := filepath.Dir(claudeLimitsFile()); dir != "." {
			_ = os.MkdirAll(dir, 0o700)
		}
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	// Whole or not at all: Claude Code may read it meanwhile.
	tmp := path + ".relay"
	if err := os.WriteFile(tmp, changed, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// withStatusLine returns the settings in data with entry, or without it.
func withStatusLine(data []byte, entry string, on bool) ([]byte, error) {
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal(data, &parsed); err != nil || parsed == nil {
		return nil, errors.New("Claude Code’s settings file can’t be read as JSON. Fix it, then try again.")
	}
	has := bytes.Contains(data, []byte(entry))
	var out []byte
	switch {
	case on == has:
		return data, nil
	case on:
		if _, taken := parsed["statusLine"]; taken {
			return nil, errors.New("Claude Code already has a status line of your own. Relay leaves it as it is.")
		}
		end := ",\n"
		if len(parsed) == 0 {
			end = "\n"
		}
		out = bytes.Replace(data, []byte("{"), []byte("{\n  "+entry+end), 1)
		out = bytes.Replace(out, []byte(end+"\n"), []byte(end), 1)
	default:
		for _, piece := range []string{"\n  " + entry + ",", entry + ",", "\n  " + entry, entry} {
			if bytes.Contains(data, []byte(piece)) {
				out = bytes.Replace(data, []byte(piece), nil, 1)
				break
			}
		}
	}
	if !json.Valid(out) {
		return nil, errors.New("Claude Code’s settings file has an unexpected form. Relay left it as it was.")
	}
	return out, nil
}

// refreshUsage reads the limits again, off the main thread.
func (w *window) refreshUsage() {
	v := current
	go func() {
		all := readUsage(v)
		w.c.Post(func() { w.usage.Set(all) })
	}()
}

// watchUsage refreshes the limits until done closes.
func (w *window) watchUsage(done <-chan struct{}) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			w.c.Post(w.refreshUsage)
		case <-done:
			return
		}
	}
}

// systemGlass is whether macOS draws the glass, which pictures of the window
// alone lack (see e2e.go).
var systemGlass = true

// usageView makes the pill over the window's bottom right corner, of the
// system's Liquid Glass where macOS has it, unless the user has it flat: for
// each tool a ring with the limit it is nearest to.
func (w *window) usageView() {
	const height, inset = 32, cardMargin + 10
	ui.Row().Label("Usage limits").Style(
		s.Position(s.Absolute), s.Right(inset), s.Bottom(inset), s.Height(height), s.Radius(height/2), s.Padding(4), s.Gap(4), s.Align(s.Center),
	).Children(func() {
		// Behind the rings: the glass, or a flat surface.
		behind := s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Radius(height/2))
		ui.Show(w.glassy, func() {
			ui.Box().Style(behind).Material(glass.Glass{Native: systemGlass})
		}, func() {
			ui.Box().Style(behind, s.BorderWidth(1), s.BorderColor(raisedBorder), s.Background(raisedColor))
		})
		ui.For(w.usage, func(u usage) string { return fmt.Sprint(u.name, u.at.UnixNano(), u.note) }, w.usageRing)
	})
}

// usageNear is the percent used from which a limit is near: its ring takes a
// color, and says the number.
const usageNear = 80

// usageRing makes the ring of u. A click opens its settings.
func (w *window) usageRing(u usage) {
	used := func() float64 { return u.fullest(time.Now()) }
	b := ui.ButtonBase().KeepFocus().Label(func() string { return u.name + ". " + strings.Join(u.lines(time.Now()), ". ") }).
		Style(s.Height(24), s.Gap(4), s.Radius(100), s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true), s.Dynamic(func() s.Attr {
			return s.Of(s.TextColor(w.look().primary), s.Hover(s.Background(w.look().hover)))
		})).
		OnClick(func() { showSettingsPage("AI Tools") }).
		Children(func() {
			ui.Row().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
				if len(u.limits) > 0 {
					lk := w.look()
					drawRing(p, r, 2, 0, used()/100, lk.outline, usageColor(used(), lk.primary))
				}
			}).Children(func() { drawLogo(u.icon, 14) })
			if n := used(); n >= usageNear {
				ui.Text(fmt.Sprintf("%.0f%%", n)).Style(s.Margin(0, 8, 0, 0), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.FontFeatures("tnum"))
			}
		})
	ui.TooltipBase(b, func() string { return u.name + "\n" + strings.Join(u.lines(time.Now()), "\n") }, func(tip ui.Element) {
		tip.Style(tipLook, s.Padding(9, 12, 10, 12))
		w.usageTip(u, time.Now())
	})
}

// fullest returns the percent used of the limit that u is nearest to.
func (u usage) fullest(now time.Time) float64 {
	most := 0.0
	for _, l := range u.limits {
		most = max(most, l.now(now))
	}
	return most
}

// usageColor warns as a limit nears.
func usageColor(used float64, usual s.Color) s.Color {
	switch {
	case used >= 95:
		return s.LightDark(s.Hex("#d92d20"), s.Hex("#ff5c50"))
	case used >= usageNear:
		return s.LightDark(s.Hex("#c77700"), s.Hex("#ffb340"))
	}
	return usual
}

// lines says each limit of u, and how old they are.
func (u usage) lines(now time.Time) []string {
	var out []string
	for _, l := range u.limits {
		line := fmt.Sprintf("%s limit: %.0f%% used", l.name, l.now(now))
		if now.Before(l.resets) {
			line += ", resets in " + span(l.resets.Sub(now))
		}
		out = append(out, line)
	}
	if u.note != "" {
		return []string{u.note}
	}
	if old := now.Sub(u.at); old >= time.Minute {
		out = append(out, "Updated "+span(old)+" ago")
	}
	return out
}

// span says how long d is, as "2 h 5 min".
func span(d time.Duration) string {
	minutes := max(int(d.Minutes()), 1)
	switch {
	case minutes >= 48*60:
		return fmt.Sprintf("%d days", minutes/(24*60))
	case minutes >= 60 && minutes%60 != 0:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	case minutes >= 60:
		return fmt.Sprintf("%d h", minutes/60)
	}
	return fmt.Sprintf("%d min", minutes)
}

// usageTip makes the tooltip of u's ring: each of its limits, with a bar.
func (w *window) usageTip(u usage, now time.Time) {
	const width, height = 72*barPitch - (barPitch - barDot), 4*barPitch - (barPitch - barDot)
	quiet := s.Of(s.FontWeight(s.Regular), s.TextColor(colorTertiary), s.FontFeatures("tnum"))
	ui.Text(u.name)
	if u.note != "" {
		ui.Text(u.note).Style(quiet)
		return
	}
	for _, l := range u.limits {
		used := l.now(now)
		ui.Column().Style(s.Width(width), s.Padding(6, 0, 4, 0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(l.name).Style(quiet)
				ui.Text(fmt.Sprintf("%.0f%% used", used)).Style(quiet, s.TextColor(usageColor(used, colorSecondary)))
			})
			ui.Box().Style(s.Width(width), s.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawBar(p, r, float32(used/100), false, usageColor(used, colorDone), capBorder)
			})
			if now.Before(l.resets) {
				ui.Text("Resets in "+span(l.resets.Sub(now))).Style(quiet, s.FontSize(12), s.FixedLineHeight(16))
			}
		})
	}
	if old := now.Sub(u.at); old >= time.Minute {
		ui.Text("Updated "+span(old)+" ago").Style(quiet, s.FontSize(12), s.FixedLineHeight(16))
	}
}
