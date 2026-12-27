package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"

	"relay/modules/display"
	"relay/modules/keyboard"
	"relay/modules/settings"
)

// The preferences: the settings, and the two that versions before 0.2 kept
// on their own.
const (
	settingsKey    = "settings"
	appearanceKey  = "appearance"
	translucentKey = "translucent"
)

// defaults are the settings until the user changes them.
var defaults = settings.Values{
	RestoreTabs:          true,
	RestoreAgents:        true,
	KeepRunning:          true,
	TabAtLaunch:          true,
	AutoUpdate:           true,
	UpdateUnseen:         true,
	AgentControl:         settings.AgentControlOwn,
	Folder:               settings.FolderHome,
	ConfirmClose:         true,
	Appearance:           settings.AppearanceSystem,
	InterfaceStyle:       settings.InterfaceStyleGlass,
	ShowFolder:           true,
	FontSize:             13,
	LineHeight:           1.1,
	Cursor:               settings.CursorBlock,
	CursorBlink:          true,
	ScrollbackMB:         10,
	ScrollSpeed:          1,
	RightClick:           settings.RightClickMenu,
	ClipboardRead:        settings.ClipboardReadAsk,
	Notifications:        true,
	CommandNotifications: true,
	AgentNotifications:   true,
	DockBadge:            true,
	MenuBarAgents:        true,
	BellSound:            true,
	BellBounce:           true,
}

// current is the settings in effect. Main thread only.
var current = defaults

// wasOpaque is whether the user had turned the translucent background off,
// a setting of its own before the interface styles took it over: what they
// saved since has no such setting any more.
func wasOpaque() bool {
	saved := struct {
		Translucent    *bool
		InterfaceStyle string
	}{}
	preferences.Get(settingsKey, &saved)
	if saved.Translucent == nil && saved.InterfaceStyle == "" {
		translucent := true
		preferences.Get(translucentKey, &translucent)
		return !translucent
	}
	return saved.Translucent != nil && !*saved.Translucent
}

// loadSettings returns the settings the user chose.
func loadSettings() settings.Values {
	v := defaults
	preferences.Get(appearanceKey, &v.Appearance)
	preferences.Get(settingsKey, &v)
	switch v.Appearance {
	case settings.AppearanceSystem, settings.AppearanceLight, settings.AppearanceDark:
	default:
		v.Appearance = settings.AppearanceSystem
	}
	if v.InterfaceStyle != settings.InterfaceStyleClassic {
		v.InterfaceStyle = settings.InterfaceStyleGlass
	}
	if wasOpaque() {
		v.InterfaceStyle = settings.InterfaceStyleClassic
	}
	v.FontSize = min(max(v.FontSize, 8), 32)
	v.LineHeight = min(max(v.LineHeight, 1), 2)
	v.ScrollSpeed = min(max(v.ScrollSpeed, 0.25), 4)
	v.ScrollbackMB = min(max(v.ScrollbackMB, 1), 1000)
	// The user may have changed it in System Settings.
	v.OpenAtLogin = mygo.App.OpenAtLogin()
	v.AutoUpdate = updater.AutomaticChecks()
	return v
}

// applySettings puts v into effect in every window and keeps it for the
// next launch.
func applySettings(v settings.Values) {
	old := current
	if v == old {
		return
	}
	if v.OpenAtLogin != old.OpenAtLogin {
		if err := mygo.App.SetOpenAtLogin(v.OpenAtLogin); err != nil {
			v.OpenAtLogin = old.OpenAtLogin
			// Once the window's call has returned: the dialog waits.
			go showError("Relay can’t change its login item", err)
			defer showSettings()
		}
	}
	if v.AutoUpdate != old.AutoUpdate {
		updater.SetAutomaticChecks(v.AutoUpdate)
	}
	if updatesUnseen(v) != updatesUnseen(old) {
		updater.SetAutomaticDownloads(updatesUnseen(v))
	}
	if v.ClaudeLimits != old.ClaudeLimits {
		if err := connectClaude(v.ClaudeLimits); err != nil {
			v.ClaudeLimits = old.ClaudeLimits
			go showError("Relay can’t change Claude Code’s status line", err)
			defer showSettings()
		}
	}
	if v.Hotkey != old.Hotkey {
		if err := setHotkey(old.Hotkey, v.Hotkey, toggleRelay); err != nil {
			v.Hotkey = old.Hotkey
			go showError("Relay can’t use this shortcut", err)
			defer showSettings()
		}
	}
	if v.QuickHotkey != old.QuickHotkey {
		if err := setHotkey(old.QuickHotkey, v.QuickHotkey, toggleQuick); err != nil {
			v.QuickHotkey = old.QuickHotkey
			go showError("Relay can’t use this shortcut", err)
			defer showSettings()
		}
	}
	if v.AgentSkill != old.AgentSkill {
		if err := teachAgents(v.AgentSkill); err != nil {
			v.AgentSkill = old.AgentSkill
			go showError("Relay can’t change the skill", err)
			defer showSettings()
		}
	}
	current = v
	_ = preferences.Set(settingsKey, v)

	if v.Appearance != old.Appearance {
		mygo.Theme.SetSource(mygo.ThemeSource(v.Appearance))
	}
	if v.OptionAsAlt != old.OptionAsAlt && shortcuts != nil {
		shortcuts.SetOptionAsAlt(v.OptionAsAlt)
	}
	if v.DockBadge != old.DockBadge {
		updateBadge()
	}
	if v.MenuBarAgents != old.MenuBarAgents {
		updateTray(agentRows(allWindows(nil)), time.Now())
	}
	for win, w := range windows {
		if v.InterfaceStyle != old.InterfaceStyle {
			win.SetVibrancy(material(v.InterfaceStyle))
		}
		win.Update(func() {
			w.prefs.Set(v)
			for _, t := range w.tabs.Peek() {
				for _, p := range t.panes() {
					p.apply(v, old)
				}
			}
		})
	}
}

// apply changes what of v differs from old in a running terminal. The
// shell, the scrollback, Option as Alt and the clipboard are chosen as a
// terminal starts: those of new tabs.
func (p *pane) apply(v, old settings.Values) {
	if v.LightTheme != old.LightTheme || v.DarkTheme != old.DarkTheme {
		p.term.SetTheme(themes(v))
	}
	if f := p.font(v); v.FontFamily != old.FontFamily || v.FontSize != old.FontSize ||
		v.LineHeight != old.LineHeight || v.ThickenFont != old.ThickenFont {
		p.term.SetFont(f)
	}
	if (v.Cursor != old.Cursor || v.CursorBlink != old.CursorBlink) && !p.running.Peek() {
		// As a program asks for it (DECSCUSR); one running has its own.
		n := map[settings.Cursor]byte{settings.CursorBlock: '1', settings.CursorUnderline: '3', settings.CursorBar: '5'}[v.Cursor]
		if !v.CursorBlink {
			n++
		}
		p.term.Feed([]byte{0x1b, '[', n, ' ', 'q'})
	}
	p.term.SetScrollMultiplier(scrollSpeed(v))
	p.term.SetCopyOnSelect(copyOnSelect(v))
	p.term.SetRightClick(rightClick(v))
}

// terminalOptions are the options that v chooses for a new terminal.
func terminalOptions(v settings.Values) terminal.Options {
	o := terminal.Options{
		Font:             font(v),
		NoBlink:          !v.CursorBlink,
		Scrollback:       v.ScrollbackMB * 1_000_000,
		ScrollMultiplier: scrollSpeed(v),
		OptionAsAlt:      v.OptionAsAlt,
		CopyOnSelect:     copyOnSelect(v),
		RightClick:       rightClick(v),
		// The room of the Header above: the text starts where its icon does.
		Padding: terminal.Padding{X: 16, Y: 8},
		// The card behind it draws its background, translucent or not.
		Transparent:      true,
		ShellIntegration: true,
	}
	o.Theme, o.DarkTheme = themes(v)
	if v.Shell != "" {
		o.Command = []string{v.Shell, "-l"}
	}
	switch v.Cursor {
	case settings.CursorBar:
		o.Cursor = terminal.CursorBar
	case settings.CursorUnderline:
		o.Cursor = terminal.CursorUnderline
	}
	switch v.ClipboardRead {
	case settings.ClipboardReadAsk:
		o.ClipboardRead = terminal.ClipboardAsk
	case settings.ClipboardReadAllow:
		o.ClipboardRead = terminal.ClipboardAllow
	}
	return o
}

func font(v settings.Values) terminal.Font {
	return terminal.Font{Family: v.FontFamily, Size: float32(v.FontSize), LineHeight: float32(v.LineHeight), Thicken: v.ThickenFont}
}

func scrollSpeed(v settings.Values) terminal.ScrollMultiplier {
	return terminal.ScrollMultiplier{Precision: float32(v.ScrollSpeed), Discrete: float32(3 * v.ScrollSpeed)}
}

func copyOnSelect(v settings.Values) terminal.CopyOnSelect {
	if v.CopyOnSelect {
		return terminal.CopyOnSelectClipboard
	}
	return terminal.CopyOnSelectNone
}

func rightClick(v settings.Values) terminal.RightClickAction {
	switch v.RightClick {
	case settings.RightClickPaste:
		return terminal.RightClickPaste
	case settings.RightClickCopyOrPaste:
		return terminal.RightClickCopyOrPaste
	}
	return terminal.RightClickContextMenu
}

// material is the material behind the windows: the desktop, blurred, shows
// through those of glass.
func material(style settings.InterfaceStyle) mygo.Vibrancy {
	if style == settings.InterfaceStyleGlass {
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}

// shortcuts makes the app's shortcuts work in every keyboard layout, or is
// nil where it could not start.
var shortcuts keyboard.Shortcuts

func startShortcuts() {
	k, err := keyboard.NewShortcuts()
	if err != nil {
		return // shortcuts still work in Latin layouts
	}
	shortcuts = k
	k.SetOptionAsAlt(current.OptionAsAlt)
	k.Start()
}

// accessibility is the display settings of macOS, nil where they can't be
// read.
var accessibility display.Accessibility

func increaseContrast() bool { return accessibility != nil && accessibility.IncreaseContrast() }

// watchContrast has the windows follow the user's choice of contrast.
func watchContrast() {
	a, err := display.NewAccessibility()
	if err != nil {
		return // the usual colors
	}
	accessibility = a
	a.Watch(func() {
		on := a.IncreaseContrast()
		for win, w := range windows {
			win.Update(func() { w.contrast.Set(on) })
		}
	})
}

// settingsWindow is the settings window, made as it first opens.
var settingsWindow settings.SettingsWindow

// showSettings opens the settings window, or brings it to the front.
func showSettings() { showSettingsPage("") }

// showSettingsPage opens the settings window on a page, or on the one it
// showed last for "".
func showSettingsPage(page string) {
	if settingsWindow == nil {
		w, err := settings.NewSettingsWindow()
		if err != nil {
			showError("Relay can’t open Settings", err)
			return
		}
		settingsWindow = w
	}
	info := settingsInfo()
	info.Tools = settingsTools()
	info.Version = mygo.App.Version()
	shown := current
	settingsWindow.Show(current, info, page, func(v settings.Values) {
		// toggleDark may have changed it since the window showed it.
		if v.Appearance == shown.Appearance {
			v.Appearance = current.Appearance
		} else {
			shown.Appearance = v.Appearance
		}
		applySettings(v)
	})
}

// toggleDark has the windows go dark, or light when they are dark.
func toggleDark() {
	v := current
	v.Appearance = settings.AppearanceDark
	if mygo.Theme.IsDark() {
		v.Appearance = settings.AppearanceLight
	}
	applySettings(v)
}

// settingsInfo is what the settings window shows of the system and the app.
var settingsInfo = sync.OnceValue(func() settings.Info {
	info := settings.Info{
		Engine:     "libghostty",
		LoginShell: shellName(loginShell()),
		Defaults:   defaults,
		Libraries:  settingsLibraries(),
		Shortcuts: []settings.Shortcut{
			{Section: "Tabs and Windows", Label: "New Tab", Keys: "⌘T"},
			{Section: "Tabs and Windows", Label: "New Session", Keys: "⌘N"},
			{Section: "Tabs and Windows", Label: "Reopen Closed Tab or Pane", Keys: "⇧⌘T"},
			{Section: "Tabs and Windows", Label: "New Tab in Worktree", Keys: "⌥⌘T"},
			{Section: "Tabs and Windows", Label: "New Tab from Template", Keys: "⌥⌘N"},
			{Section: "Tabs and Windows", Label: "Rename Tab", Keys: "⌘R"},
			{Section: "Tabs and Windows", Label: "Close Tab", Keys: "⇧⌘W"},
			{Section: "Tabs and Windows", Label: "New Window", Keys: "⇧⌘N"},
			{Section: "Tabs and Windows", Label: "Close Window", Keys: "⌥⇧⌘W"},
			{Section: "Tabs and Windows", Label: "Add Project", Keys: "⌘O"},
			{Section: "Tabs and Windows", Label: "Show Previous Tab", Keys: "⇧⌘["},
			{Section: "Tabs and Windows", Label: "Show Next Tab", Keys: "⇧⌘]"},
			{Section: "Tabs and Windows", Label: "Show Previous Tab from a Terminal", Keys: "⌃⇧⇥"},
			{Section: "Tabs and Windows", Label: "Show Next Tab from a Terminal", Keys: "⌃⇥"},
			{Section: "Tabs and Windows", Label: "Go to Tab Needing You", Keys: "⌘J"},
			{Section: "Tabs and Windows", Label: "Show Agents", Keys: "⇧⌘J"},
			{Section: "Tabs and Windows", Label: "Mark as Unread", Keys: "⌥⌘U"},
			{Section: "Tabs and Windows", Label: "Go to Tab 1–9", Keys: "⌘1–⌘9"},
			{Section: "Tabs and Windows", Label: "Move Tab Up", Keys: "⌃⇧↑"},
			{Section: "Tabs and Windows", Label: "Move Tab Down", Keys: "⌃⇧↓"},
			{Section: "Panes", Label: "Split Right", Keys: "⌘D"},
			{Section: "Panes", Label: "Split Down", Keys: "⇧⌘D"},
			{Section: "Panes", Label: "Zoom Pane or Show All", Keys: "⇧⌘↩"},
			{Section: "Panes", Label: "Equalize Pane Sizes", Keys: "⌃⌘="},
			{Section: "Panes", Label: "Back to the Last Pane", Keys: "⌃⌘←"},
			{Section: "Panes", Label: "Forward", Keys: "⌃⌘→"},
			{Section: "Panes", Label: "Previous Pane", Keys: "⌘["},
			{Section: "Panes", Label: "Next Pane", Keys: "⌘]"},
			{Section: "Panes", Label: "Pane Left", Keys: "⌥⌘←"},
			{Section: "Panes", Label: "Pane Right", Keys: "⌥⌘→"},
			{Section: "Panes", Label: "Pane Above", Keys: "⌥⌘↑"},
			{Section: "Panes", Label: "Pane Below", Keys: "⌥⌘↓"},
			{Section: "Panes", Label: "Restart Pane", Keys: "⇧⌘R"},
			{Section: "Panes", Label: "Close Pane, or a Tab with One", Keys: "⌘W"},
			{Section: "Terminal", Label: "Copy", Keys: "⌘C"},
			{Section: "Terminal", Label: "Copy Last Output", Keys: "⇧⌘A"},
			{Section: "Terminal", Label: "Paste", Keys: "⌘V"},
			{Section: "Terminal", Label: "Select All", Keys: "⌘A"},
			{Section: "Terminal", Label: "Find", Keys: "⌘F"},
			{Section: "Terminal", Label: "Find Next", Keys: "⌘G"},
			{Section: "Terminal", Label: "Find Previous", Keys: "⇧⌘G"},
			{Section: "Terminal", Label: "Previous Prompt", Keys: "⇧⌘↑"},
			{Section: "Terminal", Label: "Next Prompt", Keys: "⇧⌘↓"},
			{Section: "Terminal", Label: "Clear Screen", Keys: "⌘K"},
			{Section: "Terminal", Label: "Scroll Page Up", Keys: "⇧⇞"},
			{Section: "Terminal", Label: "Scroll Page Down", Keys: "⇧⇟"},
			{Section: "View", Label: "Command Palette", Keys: "⌘P"},
			{Section: "View", Label: "Show or Hide Sidebar", Keys: "⌘B"},
			{Section: "View", Label: "Focus Sidebar", Keys: "⇧⌘E"},
			{Section: "View", Label: "Bigger Text", Keys: "⌘+"},
			{Section: "View", Label: "Smaller Text", Keys: "⌘−"},
			{Section: "View", Label: "Default Text Size", Keys: "⌘0"},
			{Section: "View", Label: "Toggle Dark Mode", Keys: "⇧⌘L"},
			{Section: "View", Label: "Open Settings", Keys: "⌘,"},
		},
	}
	for _, name := range terminal.GhosttyThemes() {
		t, err := terminal.GhosttyTheme(name)
		if err != nil {
			continue
		}
		if luminance(t.Background) > 0.4 {
			info.LightThemes = append(info.LightThemes, name)
		} else {
			info.DarkThemes = append(info.DarkThemes, name)
		}
	}
	data, _ := os.ReadFile("/etc/shells")
	for line := range strings.Lines(string(data)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "/") && !slices.Contains(info.Shells, line) {
			info.Shells = append(info.Shells, line)
		}
	}
	return info
})

// luminance returns how light c is, from 0 to 1.
func luminance(c s.Color) float64 {
	linear := func(v uint8) float64 { return math.Pow(float64(v)/255, 2.2) }
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// loginShell returns the path of the user's shell.
func loginShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/zsh"
}

// shellName returns the name of the shell at path, as "zsh".
func shellName(path string) string { return filepath.Base(path) }
