<div align="center">

<img src="docs/images/icon.png" width="128" alt="Relay's icon: a black creature with big eyes peeking over a terminal" />

# Relay

**A native macOS terminal for working with AI agents.**

Vertical tabs, projects, and split panes, powered by Ghostty's engine.

<p>
  <a href="https://github.com/a-lohinov/relay/releases/latest"><img src="https://img.shields.io/github/v/release/a-lohinov/relay?label=release&color=7A3DFF" alt="Latest release" /></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-7A3DFF" alt="macOS 14 or later" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-7A3DFF" alt="License: MIT" /></a>
</p>

[**Download**](https://github.com/a-lohinov/relay/releases/latest) &nbsp;·&nbsp; [Install](#install) &nbsp;·&nbsp; [Shortcuts](#shortcuts) &nbsp;·&nbsp; [Build from source](#build-from-source)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-dark.png">
  <img src="docs/images/window-light.png" width="840" alt="Relay with Claude, Codex, and shell tabs in the sidebar, and a Git project open in the terminal">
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

Work side by side in one tab. Zoom a pane to focus on it. Move a pane to another tab, and reopen what you closed with <kbd>⇧⌘T</kbd>.

</td>
<td width="58%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panes-dark.png">
  <img src="docs/images/panes-light.png" alt="A tab split into Vim, a test run, and a Git log">
</picture>
</td>
</tr>
<tr>
<td width="42%">

### Command Palette

Press <kbd>⌘P</kbd> to find any command, tab, or project.

</td>
<td width="58%">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/palette-dark.png">
  <img src="docs/images/palette-light.png" alt="The Command Palette listing open tabs and commands with their shortcuts">
</picture>
</td>
</tr>
</table>

- **AI agents:** tabs show which one is running, including Claude Code, Codex, and 23 others. The sidebar says what it needs, how far it is, or that it failed, and a notification tells you when you're elsewhere. <kbd>⇧⌘J</kbd> and the menu bar list them all, with how long each has worked or waited.
- **Programs that stay:** what runs in Relay keeps running while Relay is closed or updates. After a restart of the Mac, tabs reopen in the same folders, and Claude Code and Codex go on with their conversations.
- **Panes for agents:** an agent can open a pane, run your tests there, wait for them, and read the output. See [below](#let-agents-use-panes).
- **A worktree for each task:** press <kbd>⌥⌘T</kbd> and name a branch. Relay creates the worktree and starts your agent in it, and offers to remove it afterwards. Uncommitted changes go into a Git stash.
- **Usage limits:** see how much of your Codex and Claude Code limits you have used. Relay never reads your credentials.
- **Sessions and projects:** group tabs as you like, or by folder with the Git branch in view.
- **Native:** light and dark themes, a translucent glass look or an opaque classic one, and no web view.
- **Templates:** open a project with its panes and commands at once, such as an agent, a server, and tests. Save any tab as one.
- **Long commands:** see how long a command has run and how it ended, with a notification when you're elsewhere. Works with zsh.
- **From any app:** show Relay, or a quick terminal over the app you're in, with shortcuts you choose in **Settings → Shortcuts**.
- **Any keyboard layout:** shortcuts work in every input language.

## Shortcuts

| Action | Keys |
| --- | --- |
| New Tab | <kbd>⌘T</kbd> |
| New Session | <kbd>⌘N</kbd> |
| Split Right / Down | <kbd>⌘D</kbd> / <kbd>⇧⌘D</kbd> |
| Zoom Pane | <kbd>⇧⌘↩</kbd> |
| Close Pane | <kbd>⌘W</kbd> |
| Reopen Closed | <kbd>⇧⌘T</kbd> |
| Back / Forward | <kbd>⌃⌘←</kbd> / <kbd>⌃⌘→</kbd> |
| Find | <kbd>⌘F</kbd> |
| Previous / Next Prompt | <kbd>⇧⌘↑</kbd> / <kbd>⇧⌘↓</kbd> |
| New Tab in Worktree | <kbd>⌥⌘T</kbd> |
| New Tab from Template | <kbd>⌥⌘N</kbd> |
| Add Project | <kbd>⌘O</kbd> |
| Command Palette | <kbd>⌘P</kbd> |
| Go to Tab Needing You | <kbd>⌘J</kbd> |
| Show Agents | <kbd>⇧⌘J</kbd> |
| Show or Hide Sidebar | <kbd>⌘B</kbd> |

See the rest in **Settings → Shortcuts**.

## Open projects from elsewhere

Choose **Relay → Install “relay” Command…**, then open a folder as a project from any terminal:

```bash
relay .
```

Editors and scripts can open a link instead: `relay://open?path=/path/to/project`. Links only open folders. They never run commands.

## Let agents use panes

Turn on **Settings → AI Tools → Teach Claude Code and Codex to use panes**. It adds a skill to `~/.claude/skills` and `~/.agents/skills`. The commands also work by hand in any pane of Relay:

```bash
relay run -- go test ./...   # opens a pane and prints its id
relay wait 1a2b3c4d          # exits with the command's exit code
relay read 1a2b3c4d          # prints its output
relay send 1a2b3c4d "yes" --enter
relay close 1a2b3c4d
```

An agent controls only the panes it opened, unless you allow more. This guards against mistakes. It isn't a sandbox.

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

Built with [MyGo](https://github.com/egoist/mygo), [Ghostty](https://github.com/ghostty-org/ghostty), and [SettingsKit](https://github.com/Aeastr/SettingsKit), with icons from [Kubai Icons](https://github.com/kubai087/kubai-icons). Logos come from [Lobe Icons](https://github.com/lobehub/lobe-icons) and [Simple Icons](https://github.com/simple-icons/simple-icons), and belong to their owners.

[MIT License](LICENSE), except for [the logos](logos/LICENSE).
