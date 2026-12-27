package main

import (
	"fmt"
	"slices"
	"strings"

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
	// program is whether the icon is a program's.
	program bool
	run     func()
	// stays is whether the palette stays open as it runs.
	stays bool
}

// The sections of the palette.
const (
	sectionTabs      = "Open Tabs"
	sectionCommands  = "Commands"
	sectionProjects  = "New Tab in Project"
	sectionWorktrees = "New Tab in Worktree"
	sectionTemplates = "New Tab from Template"
	sectionSaved     = "Saved Templates"
	sectionTask      = "New Worktree"
	sectionMove      = "Move Pane to"
)

const (
	paletteWidth = 560
	// The palette's frame is paletteFrame wide around its sheet, whose lines
	// are 8 in from its border: their corners follow each other's.
	paletteFrame   = 4
	paletteRadius  = 22
	sheetRadius    = paletteRadius - 1 - paletteFrame
	paletteRow     = 34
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
		out = append(out, action{id: "command-" + title, title: title, keys: keys, section: sectionCommands, icon: icon, run: run})
	}
	add("New Tab", "⌘T", plusIcon, func() { w.newTab(nil) })
	add("New Session", "⌘N", sessionIcon, w.newSession)
	if w.canReopen() {
		add("Reopen Closed", "⇧⌘T", reopenIcon, w.reopen)
	}
	add("New Tab in Home", "", homeIcon, w.newHomeTab)
	add("New Window", "⇧⌘N", windowIcon, func() { newWindow() })
	add("Add Project…", "⌘O", folderAddIcon, w.chooseProject)
	if t != nil {
		pane := t.focus.Peek()
		add("Find…", "⌘F", searchIcon, func() { w.startFind(pane) })
		add("Copy Last Output", "⇧⌘A", copyIcon, func() { w.copyOutput(pane) })
		add("Previous Prompt", "⇧⌘↑", promptUpIcon, func() { w.jump(pane, false) })
		add("Next Prompt", "⇧⌘↓", promptDownIcon, func() { w.jump(pane, true) })
		add("Clear Screen", "⌘K", clearIcon, func() { pane.clear() })
		add("Split Right", "⌘D", splitRightIcon, func() { w.splitPane(pane, false) })
		add("Split Down", "⇧⌘D", splitDownIcon, func() { w.splitPane(pane, true) })
		if len(t.panes()) > 1 {
			icon := zoomIcon
			if t.zoomed.Peek() {
				icon = unzoomIcon
			}
			add(zoomLabel(t.zoomed.Peek()), "⇧⌘↩", icon, t.zoomPane)
			add("Equalize Pane Sizes", "⌃⌘=", equalizeIcon, t.equalizePanes)
			add("Close Pane", "⌘W", closeIcon, func() { w.requestClosePane(pane) })
		}
		if len(t.panes()) > 1 || len(w.tabs.Peek()) > 1 {
			add("Move Pane to…", "", moveIcon, func() { w.chooseMove(pane) })
		}
		if w.placeBeside(-1) >= 0 {
			add("Back", "⌃⌘←", backIcon, func() { w.goBack(-1) })
		}
		if w.placeBeside(1) >= 0 {
			add("Forward", "⌃⌘→", forwardIcon, func() { w.goBack(1) })
		}
		add("Restart Pane", "⇧⌘R", restartIcon, func() { w.restartPane(pane) })
		add("Rename Tab…", "⌘R", renameIcon, func() { w.startRenaming(t) })
		add("Save Tab as Template…", "", templateIcon, func() { w.startTemplate(t) })
		add(pinLabel(t), "", pinIcon, func() { w.pin(t) })
		mute := mutedIcon
		if t.muted.Peek() {
			mute = bellIcon
		}
		add(muteLabel(t), "", mute, func() { t.muted.Set(!t.muted.Peek()) })
		add("Copy Path", "", copyIcon, func() { copyPath(t.dir()) })
		add("Show in Finder", "", folderIcon, func() { showInFinder(t.dir()) })
		add("Close Tab", "⇧⌘W", closeIcon, func() { w.requestClose(t.id) })
		kind, end := "Session", "Close Session"
		if t.group.isProject() {
			kind, end = "Project", "Close All Tabs of “"+t.group.name.Peek()+"”"
		}
		add("Rename "+kind+"…", "", renameIcon, func() { w.startRenamingGroup(t.group) })
		add(end, "", closeIcon, func() { w.closeTabsOf(t.group) })
		add("Focus Sidebar", "⇧⌘E", sidebarIcon, w.focusSidebar)
	}
	if len(w.tabs.Peek()) > 1 {
		add("Go to Tab Needing You", "⌘J", attentionIcon, w.showNeedy)
	}
	add("Show Agents", "⇧⌘J", agentsIcon, w.showAgents)
	if t != nil && gitDir(t.dir()) != "" {
		add("New Worktree…", "⌥⌘T", branchIcon, w.chooseWorktree)
		if tree, ok := linkedWorktree(t.dir()); ok {
			add("Remove Worktree “"+tree.branch+"”…", "", trashIcon, func() { w.requestRemoval(tree) })
		}
	}
	add(sidebarLabel(w.sidebar.Peek()), "⌘B", sidebarIcon, w.toggleSidebar)
	add("Toggle Dark Mode", "⇧⌘L", appearanceIcon, toggleDark)
	add("Keyboard Shortcuts", "", keyboardIcon, func() { showSettingsPage("Shortcuts") })
	add("Install “"+commandName()+"” Command…", "", terminalIcon, w.installCommand)
	add("Check for Updates…", "", updateIcon, updater.CheckForUpdates)
	add("Settings…", "⌘,", settingsIcon, showSettings)
	out = append(out, w.templateActions()...)
	for _, g := range w.groups.Peek() {
		if g.isProject() && (t == nil || g != t.group) { // which has a command
			out = append(out, action{
				id: "project-" + g.id, title: g.name.Peek(), detail: shortPath(g.path), section: sectionProjects, also: "new session in project",
				icon: folderIcon, run: func() { w.newTab(g) },
			})
		}
	}
	return append(out, w.worktreeActions()...)
}

// worktreeActions are the lines that open a tab in another worktree of the
// repository that the focused pane is in.
func (w *window) worktreeActions() []action {
	g, dir := w.treeFolder()
	var out []action
	for _, tree := range gitWorktrees(dir) {
		out = append(out, action{
			id: "worktree-" + tree.dir, title: tree.branch, detail: shortPath(tree.dir), section: sectionWorktrees, also: "new session in worktree",
			icon: branchIcon, run: func() { w.newTabAt(g, tree.dir) },
		})
	}
	return out
}

// tabAction is the line that goes to t: its folder and what runs there, as
// several tabs run the same shell, or the name the user gave it.
func tabAction(t *tab, keys string, run func()) action {
	title, name := folderName(t.dir()), t.name()
	if t.custom.Peek() != "" {
		title, name = name, ""
	}
	var detail []string
	for _, part := range []string{name, t.group.name.Peek(), t.said()} {
		if part != "" && part != title {
			detail = append(detail, part)
		}
	}
	return action{
		id: "tab-" + t.id, title: title, detail: strings.Join(detail, ", "), keys: keys,
		section: sectionTabs, also: "go to open tab " + shortPath(t.dir()), icon: t.icon(), program: true, run: run,
	}
}

// verb is what Return does to a.
func (a action) verb() string {
	switch a.section {
	case sectionTabs:
		return "Show"
	case sectionCommands:
		return "Run"
	case sectionSaved:
		return "Delete"
	case sectionMove:
		return "Move"
	}
	return "Open"
}

// marked is text in runs of the look given, those that query's words found on
// a highlight.
func marked(text, query string, look s.Attr) []ui.Span {
	lower := strings.ToLower(text)
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	if len(words) == 0 || len(lower) != len(text) { // a letter whose cases differ in size
		return []ui.Span{{Text: text, Style: look}}
	}
	if strings.Contains(lower, query) {
		words = []string{query}
	}
	lit := make([]bool, len(text))
	for _, word := range words {
		// Where a word starts first: a lone letter within one says little.
		i := strings.Index(" "+lower, " "+word)
		if i < 0 && len(word) > 1 {
			i = strings.Index(lower, word)
		}
		if i >= 0 {
			for j := i; j < i+len(word); j++ {
				lit[j] = true
			}
		}
	}
	var out []ui.Span
	for from := 0; from < len(text); {
		to := from + 1
		for to < len(text) && lit[to] == lit[from] {
			to++
		}
		run := ui.Span{Text: text[from:to], Style: look}
		if lit[from] {
			run.Style = s.Of(look, s.Background(colorFound), s.Radius(3), s.TextColor(colorPrimary))
		}
		out = append(out, run)
		from = to
	}
	return out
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
	w.section, w.treesOf = "", nil
	w.palette.Set(!w.palette.Peek())
}

// paletteView makes the Command Palette, a field over the actions that
// match it. The field keeps the focus: the chosen line, the one that Enter
// runs, is its active descendant for assistive technology.
func (w *window) paletteView() {
	ui.DialogBase(w.palette, func(backdrop, panel ui.Element) {
		all, hint := w.actions(), "Search commands, tabs, and projects"
		switch w.section {
		case sectionWorktrees:
			all, hint = w.worktreeActions(), "Name a new branch, or search worktrees"
		case sectionMove:
			all, hint = w.moveActions(), "Search tabs to move the pane to"
		case sectionTemplates:
			all, hint = append(w.templateActions(), w.deleteActions()...), "Search templates"
		}
		query, chosen := ui.NewSignal(""), ui.NewSignal(0)
		inTrees := w.section == sectionWorktrees
		found := ui.NewMemoFunc(func() []action {
			list := matching(all, query.Get())
			if inTrees {
				list = append(slices.Clone(list), w.taskActions(query.Get())...)
			}
			return list
		}, func(a, b []action) bool {
			return slices.EqualFunc(a, b, func(a, b action) bool { return a.id == b.id })
		})
		chosenID := ui.NewMemo(func() string {
			if list := found.Get(); chosen.Get() < len(list) {
				return list[chosen.Get()].id
			}
			return ""
		})
		run := func(a action) {
			if w.making.Peek() != "" {
				return
			}
			if a.stays {
				a.run()
				return
			}
			w.palette.Set(false)
			// Once the palette has given the focus back.
			w.c.Post(a.run)
		}
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.Padding(72, 16, 16, 16))
		panel.Label("Command Palette").Style(raise,
			s.Width(paletteWidth), s.MaxWidth(s.Percent(100)), s.Radius(paletteRadius), s.BorderWidth(1), s.Overflow(s.Clip),
			s.BorderColor(raisedBorder), s.Background(frameColor),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.6))}),
			s.Direction(s.Vertical), s.Gap(0), s.Padding(paletteFrame, paletteFrame, 0, paletteFrame),
		)
		// The field and what it finds are a sheet of their own, in a frame
		// that says below what Return does.
		ui.Column().Style(
			s.Width(s.Fill), s.Radius(sheetRadius), s.BorderWidth(1), s.BorderColor(raisedBorder), s.Background(raisedColor), s.Overflow(s.Clip), s.NoShrink(true),
		).Children(func() {
			w.paletteSheet(all, hint, query, chosen, found, chosenID, run)
		})
		ui.Row().AccessHidden(true).Style(
			s.Width(s.Fill), s.Height(40), s.Padding(0, 8, 0, 13), s.Gap(8), s.Align(s.Center), s.NoShrink(true),
			s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorTertiary),
		).Children(func() {
			picked := func() action {
				list := found.Get()
				if i := chosen.Get(); i < len(list) && w.making.Get() == "" {
					return list[i]
				}
				return action{}
			}
			ui.Text(func() string {
				a := picked()
				if a.section == sectionTabs {
					return strings.TrimSpace(a.title + "  " + a.detail)
				}
				return a.title
			}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(colorSecondary))
			ui.Show(func() bool { return picked().title != "" }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text(func() string { return picked().verb() })
					keycaps("↩")
				})
			})
			ui.Row().Style(s.Gap(6), s.Margin(0, 0, 0, 6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text("Close")
				keycaps("esc")
			})
		})
	})
}

// paletteSheet makes the palette's field and, under it, what of all it finds,
// the chosen line of which Return runs.
func (w *window) paletteSheet(all []action, hint string, query *ui.Signal[string], chosen *ui.Signal[int], found *ui.Memo[[]action], chosenID *ui.Memo[string], run func(a action)) {
	inTrees := w.section == sectionWorktrees
	var field *ui.TextInputElement
	ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Padding(0, 16, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.TextColor(colorTertiary)).Children(func() {
		stillIcon(searchIcon)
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
		ui.Show(func() bool { return w.making.Get() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(paletteRow), s.Padding(0, 8, 0, 8), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.TextColor(colorSecondary)).Children(func() {
				ui.Row().Style(s.Width(programWidth), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					ui.Box().Style(s.Width(markSize), s.Height(markSize)).Draw(func(p *ui.Painter, r ui.Rect) { drawMark(p, r, markWorking, unknown, w.look()) })
				})
				ui.Text(func() string { return "Creating “" + w.making.Get() + "”…" }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20))
				// Git does not tell how far it is.
				ui.Box().Style(s.Width(40*barPitch-(barPitch-barDot)), s.Height(4*barPitch-(barPitch-barDot)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawBar(p, r, -1, true, colorDone, capBorder)
				})
			})
		})
		ui.For(func() []action {
			if w.making.Get() != "" {
				return nil
			}
			return found.Get()
		}, func(a action) string { return a.id }, func(a action) {
			// A section's title goes over its first line, while nothing
			// is searched: what is found is in the order it fits.
			if i := slices.IndexFunc(all, func(b action) bool { return b.section == a.section }); i >= 0 && all[i].id == a.id {
				ui.Show(func() bool { return strings.TrimSpace(query.Get()) == "" }, func() {
					ui.Text(a.section).AccessHidden(true).Style(s.Padding(6, 8, 4, 8), s.NoShrink(true), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(colorTertiary))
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
				s.Width(s.Fill), s.Height(paletteRow), s.Padding(0, 8, 0, 8), s.Gap(8), s.Radius(sheetRadius-1-8), s.Align(s.Center), s.Direction(s.Horizontal), s.NoShrink(true),
				s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
				s.Dynamic(func() s.Attr {
					if isChosen() {
						return s.Of(s.Background(glassActive), s.TextColor(colorPrimary))
					}
					return s.TextColor(colorSecondary)
				}),
			).OnClick(func() { run(a) }).Children(func() {
				// The icons share their middle.
				ui.Row().Style(s.Width(programWidth), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					if a.program {
						drawProgram(func() *ui.SVG { return a.icon }, awake)
					} else {
						drawIcon(func() *ui.SVG { return a.icon }, iconSize, isChosen)
					}
				})
				ui.Spans(func() []ui.Span {
					quiet := s.Of(s.FontWeight(s.Regular), s.TextColor(dimmed()))
					return append(marked(a.title, query.Get(), s.Attr{}), marked("  "+a.detail, query.Get(), quiet)...)
				}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if a.keys != "" {
					keycaps(a.keys)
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
		nothing := func() string {
			switch typed := strings.TrimSpace(query.Get()); {
			case len(found.Get()) > 0 || w.making.Get() != "":
				return ""
			case !inTrees:
				return "No results"
			case typed == "":
				return "A new branch starts from " + w.repo.Get().branch
			case branchNamed(typed) == "":
				return "Git doesn’t allow this branch name"
			}
			return "This branch is already checked out"
		}
		ui.DynamicOn(nothing, func(text string) {
			if text == "" {
				return
			}
			w.c.Announce(text)
			ui.Text(text).Style(s.Padding(6, 8, 6, 8), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorTertiary))
		})
	})
}
