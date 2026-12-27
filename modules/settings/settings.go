// Package settings is Relay's settings window: native, in SwiftUI with
// SettingsKit, implemented in swift/ (see AGENTS.md).
package settings

// Appearance is the light or dark look of the app.
type Appearance string

// The appearances.
const (
	AppearanceSystem Appearance = "system"
	AppearanceLight  Appearance = "light"
	AppearanceDark   Appearance = "dark"
)

// InterfaceStyle is what the interface is made of.
type InterfaceStyle string

// The styles.
const (
	InterfaceStyleClassic InterfaceStyle = "classic"
	InterfaceStyleGlass   InterfaceStyle = "glass"
)

// Folder is where the shell of a new tab starts.
type Folder string

// The folders. Tabs of a project start in the project's, whatever this is.
const (
	FolderHome    Folder = "home"
	FolderCurrent Folder = "current"
	FolderCustom  Folder = "custom"
)

// Cursor is the shape of the terminal's cursor.
type Cursor string

// The shapes.
const (
	CursorBlock     Cursor = "block"
	CursorBar       Cursor = "bar"
	CursorUnderline Cursor = "underline"
)

// RightClick is what a secondary click in the terminal does.
type RightClick string

// The actions.
const (
	RightClickMenu        RightClick = "menu"
	RightClickPaste       RightClick = "paste"
	RightClickCopyOrPaste RightClick = "copyOrPaste"
)

// ClipboardRead is what a program reading the clipboard gets.
type ClipboardRead string

// The answers.
const (
	ClipboardReadAsk   ClipboardRead = "ask"
	ClipboardReadAllow ClipboardRead = "allow"
	ClipboardReadDeny  ClipboardRead = "deny"
)

// AgentControl is which panes the agents in them may control.
type AgentControl string

// The panes.
const (
	AgentControlNone AgentControl = "none"
	AgentControlOwn  AgentControl = "own" // those they opened
	AgentControlAll  AgentControl = "all"
)

// Values are the settings the window shows and the user changes.
type Values struct {
	// OpenAtLogin starts Relay as the user logs in.
	OpenAtLogin bool
	// RestoreTabs brings the tabs of the last launch back.
	RestoreTabs bool
	// RestoreAgents has the agents in them go on with their conversations.
	RestoreAgents bool
	// KeepRunning has the programs in them run on while Relay is closed.
	KeepRunning bool
	// AutoUpdate checks for new versions in the background.
	AutoUpdate bool
	// UpdateUnseen installs them while none of Relay's windows shows.
	UpdateUnseen bool
	// TabAtLaunch opens a tab in new windows, rather than the start screen.
	TabAtLaunch bool
	// Folder is where new tabs start, and CustomFolder the folder of
	// FolderCustom.
	Folder       Folder
	CustomFolder string
	// ConfirmClose asks before closing a tab whose command is running.
	ConfirmClose bool
	// CloseWithLastTab closes the window with its last tab.
	CloseWithLastTab bool

	// Appearance is the app's look, the system's by default.
	Appearance Appearance
	// InterfaceStyle is flat and opaque, or of glass, which lets the desktop
	// show, blurred.
	InterfaceStyle InterfaceStyle
	// ShowFolder shows a tab's folder after its name.
	ShowFolder bool
	// LightTheme and DarkTheme name the terminal's colors in light and
	// dark windows: Relay's own when empty.
	LightTheme string
	DarkTheme  string

	// FontFamily is the terminal's font: the system's monospaced one when
	// empty. FontSize is in points, LineHeight a multiple of the font's.
	FontFamily  string
	FontSize    float64
	LineHeight  float64
	ThickenFont bool
	Cursor      Cursor
	CursorBlink bool

	// Shell is the path of the shell: the user's login shell when empty.
	Shell string
	// ScrollbackMB is how much output a tab keeps, in megabytes.
	ScrollbackMB int
	// ScrollSpeed is a multiple of the usual speed.
	ScrollSpeed   float64
	OptionAsAlt   bool
	CopyOnSelect  bool
	RightClick    RightClick
	ClipboardRead ClipboardRead

	// Notifications shows those that programs send, CommandNotifications
	// tells of long commands that end, and AgentNotifications of agents that
	// finish or need the user. DockBadge counts the tabs that wait for them
	// on the Dock icon, and MenuBarAgents shows the agents in the menu bar.
	Notifications        bool
	CommandNotifications bool
	AgentNotifications   bool
	DockBadge            bool
	MenuBarAgents        bool
	// BellSound plays the alert sound at a program's bell, and BellBounce
	// bounces the Dock icon while Relay is in the background.
	BellSound  bool
	BellBounce bool

	// Hotkey is the key that shows Relay over other apps, as
	// "Ctrl+Alt+Space", "" for none.
	Hotkey string
	// QuickHotkey is the one that shows the quick terminal.
	QuickHotkey string
	// AgentControl is what agents may do with the relay command, and
	// AgentSkill has Claude Code and Codex know how to.
	AgentControl AgentControl
	AgentSkill   bool

	// HideTools hides the rings of the AI tools, and HiddenTools those it
	// names, a line each. ClaudeLimits shows the limits of Claude Code, to
	// whose settings Relay adds a status line.
	HideTools    bool
	HiddenTools  string
	ClaudeLimits bool
}

// Shortcut is a keyboard shortcut the window lists.
type Shortcut struct {
	Section string
	Label   string
	Keys    string
}

// Tool is an AI tool installed on this Mac. Logo is an SVG document, or "".
type Tool struct {
	Name   string
	Detail string
	Logo   string
}

// Library is one that Relay is built with, and the text of its license.
type Library struct {
	Name    string
	License string
	Text    string
}

// Info is what the window shows that the user does not change.
type Info struct {
	Version     string
	Engine      string
	LightThemes []string
	DarkThemes  []string
	// LoginShell is the user's, and Shells those of the system.
	LoginShell string
	Shells     []string
	Shortcuts  []Shortcut
	// Tools are the AI tools installed.
	Tools []Tool
	// Libraries are those Relay is built with.
	Libraries []Library
	// Defaults are the values that Restore Defaults sets.
	Defaults Values
}

// SettingsWindow is the settings window.
//
//mygo:native
//mygo:mainthread
type SettingsWindow interface {
	// Show opens the window, or brings it to the front, showing values, on
	// the page titled page, or the one it showed last when "". onChange
	// gets the values each time the user changes one.
	Show(values Values, info Info, page string, onChange func(values Values))
}
