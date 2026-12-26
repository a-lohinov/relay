package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// action is a line of the Command Palette: a command, a tab to go to or a
// project to open a tab in.
type action struct {
	id, title string
	// detail follows the title, dimmed: a folder or a group.
	detail string
	keys   string
	// section is the title it is under while nothing is searched, and also
	// more words that find it.
	section, also string
	icon          *ui.SVG
	run           func()
}

// The sections of the palette.
const (
	sectionTabs      = "Open Sessions"
	sectionCommands  = "Commands"
	sectionProjects  = "New Session in Project"
	sectionWorktrees = "New Session in Worktree"
)

const (
	paletteWidth   = 560
	paletteRow     = 32
	paletteGap     = 2
	paletteVisible = 10
)

// actions are the lines of the palette as it opens: the other tabs, what can
// be done now, the projects, and the worktrees of the folder shown.
func (w *window) actions() []action {
	var out []action
	t := w.find(w.selected.Peek())
	for i, o := range w.ordered() {
		if o == t {
			continue // it shows already
		}
		keys := ""
		if i < 9 {
			keys = fmt.Sprint("⌘", i+1)
		}
		out = append(out, tabAction(o, keys, func() { w.show(o) }))
	}
	add := func(title, keys string, icon *ui.SVG, run func()) {
		also := ""
		if strings.Contains(title, "Session") {
			also = "tab" // as other terminals call them
		}
		out = append(out, action{id: "command-" + title, title: title, keys: keys, section: sectionCommands, also: also, icon: icon, run: run})
	}
	add("New Session", "⌘T", plusCircleIcon, func() { w.newTab(nil) })
	add("New Session in Home", "⇧⌘T", homeIcon, w.newHomeTab)
	if t != nil {
		add("New Session in “"+t.group.name.Peek()+"”", "", plusCircleIcon, func() { w.newTab(t.group) })
	}
	add("New Window", "⌘N", windowIcon, func() { newWindow() })
	add("Add Project…", "⌘O", folderAddIcon, w.chooseProject)
	if t != nil {
		pane := t.focus.Peek()
		add("Find…", "⌘F", searchIcon, func() { w.startFind(pane) })
		add("Copy Last Output", "⇧⌘A", copyIcon, func() { w.copyOutput(pane) })
		add("Clear Screen", "⌘K", clearIcon, func() { pane.term.ClearScreen() })
		add("Split Right", "⌘D", splitRightIcon, func() { w.splitPane(pane, false) })
		add("Split Down", "⇧⌘D", splitDownIcon, func() { w.splitPane(pane, true) })
		if len(t.panes()) > 1 {
			icon := zoomIcon
			if t.zoomed.Peek() {
				icon = unzoomIcon
			}
			add(zoomLabel(t.zoomed.Peek()), "⇧⌘↩", icon, t.zoomPane)
			add("Close Pane", "⌘W", closeIcon, func() { w.requestClosePane(pane) })
		}
		add("Restart Pane", "⇧⌘R", restartIcon, func() { w.restartPane(pane) })
		add("Rename Session", "⌘R", renameIcon, func() { w.startRenaming(t) })
		add(pinLabel(t), "", pinIcon, func() { w.pin(t) })
		mute := mutedIcon
		if t.muted.Peek() {
			mute = bellIcon
		}
		add(muteLabel(t), "", mute, func() { t.muted.Set(!t.muted.Peek()) })
		add("Copy Path", "", copyIcon, func() { copyPath(t.dir()) })
		add("Show in Finder", "", folderIcon, func() { showInFinder(t.dir()) })
		add("Close Session", "⇧⌘W", closeIcon, func() { w.requestClose(t.id) })
		add("Focus Sidebar", "⇧⌘E", sidebarIcon, w.focusSidebar)
	}
	if len(w.tabs.Peek()) > 1 {
		add("Go to Session Needing You", "⌘J", attentionIcon, w.showNeedy)
	}
	add(sidebarLabel(w.sidebar.Peek()), "⌘B", sidebarIcon, w.toggleSidebar)
	add("Toggle Dark Mode", "⇧⌘L", appearanceIcon, toggleDark)
	add("Keyboard Shortcuts", "", keyboardIcon, func() { showSettingsPage("Shortcuts") })
	add("Check for Updates…", "", updateIcon, updater.CheckForUpdates)
	add("Settings…", "⌘,", settingsIcon, showSettings)
	for _, g := range w.groups.Peek() {
		if g.isProject() && (t == nil || g != t.group) { // which has a command
			out = append(out, action{
				id: "project-" + g.id, title: g.name.Peek(), detail: shortPath(g.path), section: sectionProjects, also: "new session tab in project",
				icon: folderIcon, run: func() { w.newTab(g) },
			})
		}
	}
	return append(out, w.worktreeActions()...)
}

// worktreeActions are the lines that open a tab in another worktree of the
// repository that the focused pane is in.
func (w *window) worktreeActions() []action {
	t := w.find(w.selected.Peek())
	if t == nil {
		return nil
	}
	var g *group // of the project, which the worktree is of too
	if t.group.isProject() {
		g = t.group
	}
	var out []action
	for _, tree := range gitWorktrees(t.dir()) {
		out = append(out, action{
			id: "worktree-" + tree.dir, title: tree.branch, detail: shortPath(tree.dir), section: sectionWorktrees, also: "new session tab in worktree",
			icon: branchIcon, run: func() { w.newTabAt(g, tree.dir) },
		})
	}
	return out
}

// chooseWorktree shows the palette with the worktrees alone, or beeps where
// there are none.
func (w *window) chooseWorktree() {
	if len(w.worktreeActions()) == 0 {
		mygo.Shell.Beep()
		return
	}
	w.section = sectionWorktrees
	w.palette.Set(true)
}

// tabAction is the line that goes to t: its folder and what runs there, as
// several tabs run the same shell, or the name the user gave it.
func tabAction(t *tab, keys string, run func()) action {
	title, name := folderName(t.dir()), t.name()
	if t.custom.Peek() != "" {
		title, name = name, ""
	}
	var detail []string
	for _, part := range []string{name, t.group.name.Peek(), t.mark().String()} {
		if part != "" && part != title {
			detail = append(detail, part)
		}
	}
	return action{
		id: "tab-" + t.id, title: title, detail: strings.Join(detail, ", "), keys: keys,
		section: sectionTabs, also: "go to open tab " + shortPath(t.dir()), icon: t.icon(), run: run,
	}
}

// matching returns the actions having every word of query, those whose
// title starts with it first.
func matching(all []action, query string) []action {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return all
	}
	var first, rest []action
	for _, a := range all {
		title := strings.ToLower(a.title)
		text := title + " " + strings.ToLower(a.detail+" "+a.also)
		found := true
		for word := range strings.FieldsSeq(query) {
			found = found && strings.Contains(text, word)
		}
		switch {
		case !found:
		case strings.HasPrefix(title, query):
			first = append(first, a)
		default:
			rest = append(rest, a)
		}
	}
	return append(first, rest...)
}

// openPalette shows the Command Palette, or closes it.
func (w *window) openPalette() {
	w.section = ""
	w.palette.Set(!w.palette.Peek())
}

// paletteView makes the Command Palette, a field over the actions that
// match it. The field keeps the focus: the chosen line, the one that Enter
// runs, is its active descendant for assistive technology.
func (w *window) paletteView() {
	ui.DialogBase(w.palette, func(backdrop, panel ui.Element) {
		all, hint := w.actions(), "Search commands, sessions, and projects"
		if w.section != "" {
			all, hint = w.worktreeActions(), "Search worktrees"
		}
		query, chosen := ui.NewSignal(""), ui.NewSignal(0)
		found := ui.NewMemoFunc(func() []action { return matching(all, query.Get()) }, func(a, b []action) bool {
			return slices.EqualFunc(a, b, func(a, b action) bool { return a.id == b.id })
		})
		chosenID := ui.NewMemo(func() string {
			if list := found.Get(); chosen.Get() < len(list) {
				return list[chosen.Get()].id
			}
			return ""
		})
		run := func(a action) {
			w.palette.Set(false)
			// Once the palette has given the focus back.
			w.c.Post(a.run)
		}
		fade := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true})
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.Padding(72, 16, 16, 16), fade, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
		panel.Label("Command Palette").Style(
			s.Width(paletteWidth), s.MaxWidth(s.Percent(100)), s.Radius(16), s.BorderWidth(1), s.Overflow(s.Clip),
			s.BorderColor(raisedBorder), s.Background(raisedColor),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.6))}),
			s.Direction(s.Vertical), s.Gap(0), s.Padding(0),
		)
		var field *ui.TextInputElement
		ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Padding(0, 16, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.TextColor(colorTertiary)).Children(func() {
			ui.Icon(searchIcon).Style(icon16, s.NoShrink(true))
			field = ui.TextInputBase(query).Placeholder(hint).OnTextKey(func(k ui.TextKey) bool {
				n := len(found.Peek())
				switch {
				case k.Key == ui.KeyEscape:
					w.palette.Set(false)
				case k.Key != ui.KeyDown && k.Key != ui.KeyUp:
					return false
				case n == 0:
				case k.Key == ui.KeyDown && k.Mods == ui.Super:
					chosen.Set(n - 1)
				case k.Key == ui.KeyUp && k.Mods == ui.Super:
					chosen.Set(0)
				case k.Key == ui.KeyDown:
					chosen.Set((chosen.Peek() + 1) % n)
				case k.Key == ui.KeyUp:
					chosen.Set((chosen.Peek() + n - 1) % n)
				default:
					return false
				}
				return true
			}).OnSubmit(func() {
				if list := found.Peek(); chosen.Peek() < len(list) {
					run(list[chosen.Peek()])
				}
			})
			field.Label("Search").Role(ui.RoleComboBox).Expanded(true).Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.FixedLineHeight(20), s.TextColor(colorPrimary), s.PlaceholderColor(colorTertiary))
			field.Focus()
		})
		ui.Watch(query.Get, func(string, string) { chosen.Set(0) })
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(raisedBorder))
		list := ui.Column().Role(ui.RoleListBox).Label("Results")
		field.Controls(list)
		list.Style(
			s.Width(s.Fill), s.Padding(8), s.Gap(paletteGap), s.Overflow(s.Scroll),
			s.MaxHeight(16+paletteVisible*(paletteRow+paletteGap)+paletteRow/2),
		).Children(func() {
			ui.For(found.Get, func(a action) string { return a.id }, func(a action) {
				// A section's title goes over its first line, while nothing
				// is searched: what is found is in the order it fits.
				if i := slices.IndexFunc(all, func(b action) bool { return b.section == a.section }); all[i].id == a.id {
					ui.Show(func() bool { return strings.TrimSpace(query.Get()) == "" }, func() {
						ui.Text(a.section).AccessHidden(true).Style(s.Padding(6, 8, 4, 8), s.NoShrink(true), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Semibold), s.FixedLineHeight(16), s.TextColor(colorTertiary))
					})
				}
				// The dimmed text is a shade nearer on the chosen line, whose
				// background is nearer to it.
				dimmed := func() s.Color {
					if chosenID.Get() == a.id {
						return colorSecondary
					}
					return colorTertiary
				}
				isChosen := func() bool { return chosenID.Get() == a.id }
				row := ui.ButtonBase().KeepFocus().Role(ui.RoleOption).Label(spoken(a.title, a.detail)).Checked(isChosen).Style(
					s.Width(s.Fill), s.Height(paletteRow), s.Padding(0, 8, 0, 8), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Direction(s.Horizontal), s.NoShrink(true),
					s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
					s.Dynamic(func() s.Attr {
						if isChosen() {
							return s.Of(s.Background(glassActive), s.TextColor(colorPrimary))
						}
						return s.TextColor(colorSecondary)
					}),
				).OnClick(func() { run(a) }).Children(func() {
					drawIcon(func() *ui.SVG { return a.icon }, 16)
					ui.Spans(func() []ui.Span {
						return []ui.Span{{Text: a.title}, {Text: "  " + a.detail, Style: s.Of(s.FontWeight(s.Regular), s.TextColor(dimmed()))}}
					}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					if a.keys != "" {
						ui.Text(a.keys).Style(s.NoShrink(true), s.FontWeight(s.Regular), s.Dynamic(func() s.Attr { return s.TextColor(dimmed()) }))
					}
				})
				// The pointer chooses as it moves, not as the list opens or
				// scrolls under it.
				row.OnPointerMove(func(_, _ float32) {
					if i := slices.IndexFunc(found.Peek(), func(b action) bool { return b.id == a.id }); i >= 0 {
						chosen.Set(i)
					}
				})
				ui.Effect(func() {
					if isChosen() {
						field.ActiveDescendant(row)
					}
				})
				ui.Watch(isChosen, func(on, _ bool) {
					if on {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
			})
			ui.Show(func() bool { return len(found.Get()) == 0 }, func() {
				w.c.Announce("No results")
				ui.Text("No results").Style(s.Padding(6, 8, 6, 8), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorTertiary))
			})
		})
	})
}
