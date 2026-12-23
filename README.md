<div align="center">

<img src="docs/images/icon.png" width="128" alt="Relay's icon: a white star with eyes and a purple ring" />

# Relay

**A native macOS terminal for working with AI agents.**

Vertical sessions, projects, and split panes, powered by Ghostty's engine.

<p>
  <a href="https://github.com/a-lohinov/relay/releases/latest"><img src="https://img.shields.io/github/v/release/a-lohinov/relay?label=release&color=7A3DFF" alt="Latest release" /></a>
  <a href="https://github.com/a-lohinov/relay/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/a-lohinov/relay/test.yml?branch=main&label=tests" alt="Test status" /></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-7A3DFF" alt="macOS 14 or later" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-7A3DFF" alt="License: MIT" /></a>
</p>

[**Download**](https://github.com/a-lohinov/relay/releases/latest) &nbsp;·&nbsp; [Install](#install) &nbsp;·&nbsp; [Shortcuts](#shortcuts) &nbsp;·&nbsp; [Build from source](#build-from-source)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-dark.png">
  <img src="docs/images/window-light.png" width="840" alt="Relay with Claude, Codex, and shell sessions in the sidebar, and a Git project open in the terminal">
</picture>

</div>

## Install

Relay needs macOS 14 or later on Apple silicon.

```bash
curl -fsSL https://github.com/a-lohinov/relay/releases/latest/download/install.sh | sh
```

Or download the `.dmg` from the [latest release](https://github.com/a-lohinov/relay/releases/latest). Relay isn't notarized by Apple, so macOS blocks its first launch: open **System Settings → Privacy & Security** and click **Open Anyway**.

## Features

<table>
<tr>
<td width="42%">

### Split panes

Work side by side in one session. Zoom a pane to focus on it. Sessions and panes reopen in the same folders after a restart.

</td>
<td width="58%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panes-dark.png">
  <img src="docs/images/panes-light.png" alt="A session split into Vim, a test run, and a Git log">
</picture>
</td>
</tr>
<tr>
<td width="42%">

### Command Palette

Press <kbd>⌘P</kbd> to find any command, session, or project.

</td>
<td width="58%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/palette-dark.png">
  <img src="docs/images/palette-light.png" alt="The Command Palette listing commands and their shortcuts">
</picture>
</td>
</tr>
</table>

- **AI agents:** sessions show which one is running, including Claude Code, Codex, and 23 others.
- **Usage limits:** see how much of your Codex and Claude Code limits you have used. Relay never reads your credentials.
- **Projects:** group sessions by folder, with the Git branch in view.
- **Native:** light and dark themes, a translucent window, and no web view.
- **Any keyboard layout:** shortcuts work in every input language.

## Shortcuts

| Action | Keys |
| --- | --- |
| New Session | <kbd>⌘T</kbd> |
| Split Right / Down | <kbd>⌘D</kbd> / <kbd>⇧⌘D</kbd> |
| Zoom Pane | <kbd>⇧⌘↩</kbd> |
| Close Pane | <kbd>⌘W</kbd> |
| Find | <kbd>⌘F</kbd> |
| Add Project | <kbd>⌘O</kbd> |
| Command Palette | <kbd>⌘P</kbd> |
| Go to Session Needing You | <kbd>⌘J</kbd> |
| Show or Hide Sidebar | <kbd>⌘B</kbd> |

See the rest in **Settings → Shortcuts**.

## Build from source

You need [Go](https://go.dev/dl/) 1.27.5 or later and Xcode with Swift 6.

```bash
git clone https://github.com/a-lohinov/relay.git
cd relay
go tool mygo build -skip-dmg
open build/darwin-arm64/Relay.app
```

To run the tests or publish a release, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits

Built with [MyGo](https://github.com/egoist/mygo), [Ghostty](https://github.com/ghostty-org/ghostty), and [SettingsKit](https://github.com/Aeastr/SettingsKit). Logos come from [Lobe Icons](https://github.com/lobehub/lobe-icons) and [Simple Icons](https://github.com/simple-icons/simple-icons), and belong to their owners.

[MIT License](LICENSE), except for [the logos](logos/LICENSE).
