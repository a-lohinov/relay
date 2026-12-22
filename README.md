<img alt="Relay's icon: a white star with eyes and a purple ring" src="docs/images/icon.png" width="128">

# Relay

A native macOS terminal with vertical tabs, projects, and built-in awareness of AI command-line tools.

Relay is written in Go with [MyGo](https://mygo.run)'s native UI. The terminal itself is [libghostty](https://github.com/ghostty-org/ghostty), and there is no web view.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-dark.png">
  <img alt="Relay with tabs grouped in the sidebar and a terminal open in a Git project" src="docs/images/window-light.png">
</picture>

## Features

- **Vertical tabs.** Rename, pin, mute, and reorder them. A dot marks tabs that need your attention.
- **Split panes.** Split a tab right or down, drag the dividers, and zoom one pane to fill the tab.
- **Find.** Search a terminal and its history with <kbd>⌘F</kbd>.
- **Restored tabs.** Tabs and panes come back after a restart, in the same folders. Running programs and output don't.
- **Groups and projects.** Every tab belongs to a group. A project is a group tied to a folder: its tabs open there, and it stays in the sidebar between launches.
- **Command Palette.** Find any command, tab, or project with <kbd>⇧⌘P</kbd>.
- **Git.** The current branch shows beside the title, and projects can open tabs in their worktrees.
- **AI tools.** Relay detects 25 tools, including Claude Code and Codex. A tab running one takes its name, and its logo where Relay has one.
- **Program icons.** Tabs show the icon and name of what runs in them: Vim, Docker, Node.js, [Mole](https://github.com/tw93/mole), and more than 50 others.
- **Usage limits.** Rings below the terminal show how much of your Codex and Claude Code limits you have used.
- **Finder services.** Open a folder as a tab or a project from the Services menu.
- **Native look.** Light and dark appearance, a translucent background, and a System Settings–style settings window.
- **Any keyboard layout.** Shortcuts work whichever input language is active.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/palette-dark.png">
  <img alt="The Command Palette listing commands and their shortcuts" src="docs/images/palette-light.png">
</picture>

## Install

Relay needs macOS 14 or later on Apple silicon. Run this in a terminal:

```bash
curl -fsSL https://github.com/a-lohinov/relay/releases/latest/download/install.sh | sh
```

It checks the download's signature and installs Relay in your Applications folder.

You can also download the disk image from the [latest release](https://github.com/a-lohinov/relay/releases/latest). Relay isn't notarized by Apple, so macOS blocks the first launch of a copy downloaded in a browser. To allow it, open **System Settings → Privacy & Security** and click **Open Anyway**.

Relay checks for new versions once a day. You can turn this off in **Settings → General**.

## Build

You need:

- macOS 14 or later (built and tested on Apple silicon)
- [Go](https://go.dev/dl/) 1.27.5 or later
- Xcode with Swift 6

```bash
git clone https://github.com/a-lohinov/relay.git
cd relay
go tool mygo build -skip-dmg
open build/darwin-arm64/Relay.app
```

The first build needs an internet connection: it downloads libghostty and SettingsKit.

Without `-skip-dmg`, the build also makes a disk image, `build/darwin-arm64/relay-<version>-arm64.dmg`.

To rebuild and restart the app as you edit:

```bash
go tool mygo dev
```

To run the tests:

```bash
go test ./...
```

## Releases

1. Set `version` in `mygo.json` and add a section for it to `CHANGELOG.md`.
2. Push a tag of that version, such as `v0.1.0`. The Release workflow builds Relay, signs the update, and uploads both to a draft release.
3. Publish the draft. Installed copies then offer the update.

The workflow needs the update key as the repository secret `MYGO_UPDATER_PRIVATE_KEY`. Losing the key means installed copies can no longer update.

## Shortcuts

| Action | Keys |
| --- | --- |
| New Tab | <kbd>⌘T</kbd> |
| New Tab in Group | <kbd>⇧⌘T</kbd> |
| Split Right, Split Down | <kbd>⌘D</kbd>, <kbd>⇧⌘D</kbd> |
| Zoom Pane | <kbd>⇧⌘↩</kbd> |
| Previous or Next Pane | <kbd>⌘[</kbd> <kbd>⌘]</kbd> |
| Close Pane, or a tab with one | <kbd>⌘W</kbd> |
| Close Tab | <kbd>⌥⌘W</kbd> |
| Find | <kbd>⌘F</kbd> |
| Find Next or Previous | <kbd>⌘G</kbd> <kbd>⇧⌘G</kbd> |
| New Window | <kbd>⌘N</kbd> |
| Add Project | <kbd>⌘O</kbd> |
| Command Palette | <kbd>⇧⌘P</kbd> |
| Show or Hide Sidebar | <kbd>⌘&#92;</kbd> |
| Previous or Next Tab | <kbd>⇧⌘[</kbd> <kbd>⇧⌘]</kbd> |
| Go to Tab 1–8, Last Tab | <kbd>⌘1</kbd>–<kbd>⌘8</kbd>, <kbd>⌘9</kbd> |
| Move Tab Up or Down | <kbd>⌃⇧↑</kbd> <kbd>⌃⇧↓</kbd> |
| Clear Screen | <kbd>⌘K</kbd> |
| Settings | <kbd>⌘,</kbd> |

The full list is in **Settings → Shortcuts**.

## Usage limits and privacy

Relay reads limits only from what the tools leave on your Mac. It doesn't read their credentials or contact their servers.

- **Codex:** read from its session logs. Works without setup.
- **Claude Code:** off by default. Turning on **Settings → AI Tools → Show usage limits** adds a `statusLine` entry to Claude Code's settings file. Turning it off removes the entry. If you already have a status line, Relay leaves it alone.
- **Other tools:** shown without limits.

## Project layout

| Path | Contents |
| --- | --- |
| `*.go` | The app: windows, sidebar, tabs, palette, menus |
| `modules/` | Native Swift modules: settings, keyboard, display, Finder services |
| `licenses/` | Licenses of the libraries, shown in **Settings → About** |
| `logos/` | Logos of the AI tools and programs |
| `AppIcon.icon` | The app icon, for Icon Composer |
| `mygo.json` | App name, identifier, and build settings |

## Credits

- [MyGo](https://github.com/egoist/mygo): app framework and native UI
- [Ghostty](https://github.com/ghostty-org/ghostty): terminal emulation, through libghostty
- [SettingsKit](https://github.com/Aeastr/SettingsKit): settings window
- [Lobe Icons](https://github.com/lobehub/lobe-icons): AI tool logos
- [Simple Icons](https://github.com/simple-icons/simple-icons): program logos

Product names and logos belong to their owners. Relay is not affiliated with them.

## License

Relay is available under the [MIT License](LICENSE). The logos in `logos/` are not: see [their own notice](logos/LICENSE).
