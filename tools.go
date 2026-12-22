package main

import (
	"context"
	"embed"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/modules/settings"
)

//go:embed logos/*.svg
var logos embed.FS

// aiTool is a command-line AI tool that Relay knows.
type aiTool struct {
	name string
	// commands are the names its program has.
	commands []string
	// logo is its file in logos, "" where Relay has none.
	logo string
	// needs is a folder in the home folder that it makes, for a command
	// that programs of other kinds share its name with.
	needs string
	// stays is whether it takes the terminal over until the user leaves it,
	// as an editor. AI tools do.
	stays bool
	// read reads its limits, nil for a tool that leaves them nowhere.
	read func() (usage, bool)
}

var aiTools = []aiTool{
	{name: "Claude Code", commands: []string{"claude"}, logo: "claude", read: claudeUsage},
	{name: "Codex", commands: []string{"codex"}, logo: "codex", read: codexUsage},
	{name: "Gemini CLI", commands: []string{"gemini"}, logo: "geminicli"},
	{name: "Antigravity CLI", commands: []string{"agy"}, logo: "antigravity"},
	{name: "Cursor CLI", commands: []string{"cursor-agent"}, logo: "cursor"},
	{name: "Grok", commands: []string{"grok"}, logo: "grok"},
	{name: "GitHub Copilot CLI", commands: []string{"copilot"}, logo: "githubcopilot"},
	{name: "OpenCode", commands: []string{"opencode"}, logo: "opencode"},
	{name: "Amp", commands: []string{"amp"}, logo: "amp"},
	{name: "Droid", commands: []string{"droid"}},
	{name: "Qwen Code", commands: []string{"qwen"}, logo: "qwen"},
	{name: "Kimi CLI", commands: []string{"kimi"}, logo: "kimi"},
	{name: "Kiro CLI", commands: []string{"kiro-cli"}, logo: "kiro"},
	{name: "Mistral Vibe", commands: []string{"vibe"}, logo: "mistral", needs: ".vibe"},
	{name: "Goose", commands: []string{"goose"}, logo: "goose", needs: ".config/goose"},
	{name: "Cline CLI", commands: []string{"cline"}, logo: "cline"},
	{name: "Kilo Code CLI", commands: []string{"kilo", "kilocode"}, logo: "kilocode"},
	{name: "Junie", commands: []string{"junie"}, logo: "junie"},
	{name: "Devin", commands: []string{"devin"}, logo: "devin"},
	{name: "OpenHands", commands: []string{"openhands"}, logo: "openhands"},
	{name: "Qoder CLI", commands: []string{"qodercli"}, logo: "qoder"},
	{name: "CodeBuddy", commands: []string{"codebuddy"}, logo: "codebuddy"},
	{name: "Auggie", commands: []string{"auggie"}},
	{name: "Crush", commands: []string{"crush"}},
	{name: "Aider", commands: []string{"aider"}},
}

// shortName is what tabs call t: "Claude" for Claude Code.
func (t aiTool) shortName() string {
	return strings.TrimSuffix(strings.TrimSuffix(t.name, " CLI"), " Code")
}

// logoSVG is the document of t's logo, "" for none.
func (t aiTool) logoSVG() string {
	data, _ := logos.ReadFile("logos/" + t.logo + ".svg")
	return string(data)
}

var (
	icons   sync.Map // of logos, by their files
	inColor sync.Map // the icons among them that have colors of their own
)

// drawIcon makes the icon that icon gives, size wide and high, and follows
// it: a logo with colors of its own in them, others in the text's.
func drawIcon(icon func() *ui.SVG, size float32) {
	ui.DynamicOn(icon, func(svg *ui.SVG) {
		look := s.Of(s.Width(size), s.Height(size), s.NoShrink(true))
		if _, ok := inColor.Load(svg); ok {
			ui.Image(svg).Style(look)
		} else {
			ui.Icon(svg).Style(look)
		}
	})
}

// icon is t's logo, or the terminal's icon for none.
func (t aiTool) icon() *ui.SVG {
	if t.logo == "" {
		return terminalIcon
	}
	if icon, ok := icons.Load(t.logo); ok {
		return icon.(*ui.SVG)
	}
	svg := t.logoSVG()
	icon, _ := icons.LoadOrStore(t.logo, ui.MustParseSVG([]byte(svg)))
	if !strings.Contains(svg, "currentColor") {
		inColor.Store(icon, true)
	}
	return icon.(*ui.SVG)
}

// configured is whether the folder that t needs is there.
func (t aiTool) configured() bool {
	if t.needs == "" {
		return true
	}
	home, _ := os.UserHomeDir()
	_, err := os.Stat(filepath.Join(home, t.needs))
	return err == nil
}

// installed is whether one of the folders in path has t's program.
func (t aiTool) installed(path []string) bool {
	if !t.configured() {
		return false
	}
	for _, dir := range path {
		for _, name := range t.commands {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return true
			}
		}
	}
	return false
}

// installedTools are the tools on this Mac now. It waits for the shell the
// first time: not for the main thread.
func installedTools() []aiTool {
	path := programPath()
	return slices.DeleteFunc(slices.Clone(aiTools), func(t aiTool) bool { return !t.installed(path) })
}

// programPath is where programs are: the shell's PATH, which apps opened
// from Finder do not get, and the folders that installers use.
var programPath = sync.OnceValue(func() []string {
	home, _ := os.UserHomeDir()
	path := append(filepath.SplitList(shellPath()), filepath.SplitList(os.Getenv("PATH"))...)
	path = append(path, "/opt/homebrew/bin", "/usr/local/bin")
	for _, dir := range []string{".local/bin", "bin", ".bun/bin", ".npm-global/bin", ".cargo/bin", "go/bin", ".volta/bin", "Library/pnpm", ".opencode/bin", ".grok/bin"} {
		path = append(path, filepath.Join(home, dir))
	}
	path = slices.DeleteFunc(path, func(dir string) bool { return !filepath.IsAbs(dir) })
	slices.Sort(path)
	return slices.Compact(path)
})

// shellPath asks the login shell for the PATH its startup files set.
func shellPath() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const mark = "relay-path:"
	cmd := exec.CommandContext(ctx, loginShell(), "-l", "-i", "-c", "/usr/bin/printenv PATH | /usr/bin/sed 's/^/"+mark+"/'")
	// Of its own session: an interactive shell takes the terminal that
	// Relay may have been started from.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = time.Second
	out, _ := cmd.Output()
	for line := range strings.Lines(string(out)) {
		if _, path, ok := strings.Cut(line, mark); ok {
			return strings.TrimSpace(path)
		}
	}
	return ""
}

// hidden is whether v keeps the tool of name out of the bar.
func hidden(v settings.Values, name string) bool {
	return slices.Contains(strings.Split(v.HiddenTools, "\n"), name)
}

// settingsTools are the tools installed, as the settings list them.
func settingsTools() []settings.Tool {
	var out []settings.Tool
	for _, t := range installedTools() {
		detail := "Doesn’t share its limits with other apps."
		switch t.name {
		case "Claude Code":
			detail = "Shares its limits once you turn that on below."
		case "Codex":
			detail = "Limits come from its logs on this Mac."
		}
		out = append(out, settings.Tool{Name: t.name, Detail: detail, Logo: t.logoSVG()})
	}
	return out
}
