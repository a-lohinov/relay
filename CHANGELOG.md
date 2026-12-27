# Changelog

## 0.2.0

Programs and agents keep running while Relay is closed, agents can use panes, and Relay has a new look.

- Programs keep running after Relay quits, crashes, or updates, and their panes come back as they were. Closing a pane, tab, or window still ends them, as “Quit and End All Programs” (⌥⌘Q) does for all. A restart of the Mac ends them too. Settings → General turns this off.
- Agents can use panes: `relay run` opens one beside theirs and runs a command, `relay wait` returns its exit code, `relay read` prints its output, `relay send` types into it, and `relay close` closes it. They control only the panes they opened, unless you allow more in Settings → AI Tools. The same page can teach Claude Code and Codex to use the commands.
- ⇧⌘T reopens the tab or pane you closed last, in the same folder and place, and its agent goes on with their conversation. New Tab in Home has no shortcut any more.
- ⌃⌘← and ⌃⌘→ go back and forward through the panes you were at
- “Move Pane to…” puts a pane into another tab or one of its own while its program runs, and ⌃⌘= gives the panes of a tab the same size
- The quick terminal opens over any app, full-screen ones too, and hides when you turn to something else. Choose its shortcut in Settings → Shortcuts.
- Updates install by themselves while none of Relay's windows shows and nothing would be interrupted. Settings → General turns it off.
- Claude Code and Codex go on with their conversations after Relay restarts, each in its own pane. They wait for your next message rather than start to work. Settings → General turns it off.
- ⇧⌘J lists the agents in all windows: which wait for you, which work, and for how long. Return or a click shows one.
- An icon in the menu bar shows the same while an agent runs, beside the number of those that wait for you. Settings → Notifications turns it off.
- Relay shows again when Claude Code works, and when it asks for permission or an answer
- The sidebar's rows are tabs, and a session is a titled group of them. The plus button and ⌘T open a tab in the current session, ⌘N opens a new session, and New Window moves to ⇧⌘N. Right-click the plus button or the sidebar for the rest.
- Shells, Claude, and Codex are little flames in the sidebar, the panes, and the Command Palette. They burn high while they work, wave when they need you, cheer when they're done, smoke when something fails, and fall asleep when nothing happens. Rest the pointer on one to pet it.
- A tab's status is a mark of dots: a wave while it works, an arrow when it needs you, a diamond when it finished, and a cross when it failed
- Dotted bars show how far an agent is, under the header of its pane, and how much of your Codex and Claude limits you used
- Settings → Appearance has an Interface Style. Glass lets the desktop show through the window, and Classic is opaque. It replaces the translucent background setting.
- New line icons, which move under the pointer: a plus turns, a bell rings, and the lid of the trash lifts
- Lighter text: titles and headings are no longer semibold
- Tooltips and the Command Palette show keys on caps of their own, and the palette highlights what your search found and says what Return does
- With no tab open, the card shows the night sky typed in characters: stars and constellations, clusters, nebulae, and galaxies, with meteors, comets, and satellites passing by
- Drag a tab to move it within its session or to another one, and drag a session by its title. A line shows where it goes.
- A session's color is the color of its title. The folder icon and the dot are gone, and session titles line up with the icons of their tabs.
- Sessions fold smoothly, the highlight slides to the tab you choose, and tabs glide as they come, go, and move
- Shorter context menus. What left them is in the menu bar or the Command Palette, which also deletes templates.
- ⌥⌘U marks a tab as unread
- A tab's row says what its agent asks for, how far it is, or that an error stopped it, as far as the agent reports it
- A notification tells when an agent finishes, fails, or needs you in a tab you aren't looking at. The Dock icon counts the tabs that wait for you. Settings → Notifications turns off either.
- ⌥⌘T creates a worktree for the branch you type, and starts an agent in it. Relay puts it beside the repository, in a folder that ends in “-worktrees”.
- Relay offers to remove a worktree it made once you close its last tab, and “Remove Worktree…” removes any. Uncommitted changes go into a Git stash, the folder to the Trash, and the branch stays.
- A pane's header shows how long a command has been running, and how it ended: the time it took, or its exit code. A notification tells when a command of 10 seconds or more ends in a tab you aren't looking at. Both work with zsh, and Settings turns the notification off.
- ⇧⌘↑ and ⇧⌘↓ jump to the previous and next prompt, as ⌘↑ and ⌘↓ do in the terminal
- `relay .` opens a folder as a project from another terminal or an editor, as `relay://open?path=/path/to/project` links do. Install the command from the Relay menu.
- A shortcut of your choice shows or hides Relay from any app. Set it in Settings → Shortcuts.
- Templates open a project with its panes and their commands at once. ⌥⌘N lists them, with one for an agent, a server, and tests. “Save Tab as Template…” in the Shell menu makes your own.

## 0.1.2

- ⇧⌘A copies the output of the last command, without the prompt. It is also in the Edit menu and the Command Palette.
- A new app icon

## 0.1.1

A polish of the interface.

- Tabs are called sessions
- Each pane is a card of its own, with buttons to split, zoom, and close it
- Drag the sidebar's edge to resize it, or past its least width to hide it
- Sessions show when an agent is working, has finished, or needs you
- Usage limits are in a Liquid Glass pill in the corner of the window
- New shortcuts, among them ⌘P for the Command Palette, ⌘B for the sidebar, ⌘J for the session that needs you, and ⌥⌘ with the arrows for the panes. ⇧⌘W now closes the session rather than the window. Settings lists them all.
- The Command Palette lists open sessions first
- macOS shows the tooltips
- Better contrast for the terminal's colors and dimmed text, and better labels for VoiceOver

## 0.1.0

The first version of Relay.

- Vertical tabs in groups and projects, with split panes that zoom
- Tabs and panes come back after a restart
- Find in the terminal, and a Command Palette for everything else
- The icon and name of the program running in each tab
- Usage limits of Codex and Claude Code
- Light and dark appearance, a translucent background, and Ghostty's color themes
- Automatic updates
