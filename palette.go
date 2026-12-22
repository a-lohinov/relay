package main

import (
	"fmt"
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
	icon   *ui.SVG
	run    func()
}

const (
	paletteWidth   = 560
	paletteRow     = 32
	paletteGap     = 2
	paletteVisible = 10
)

// actions are the lines of the palette as it opens: what can be done now.
func (w *window) actions() []action {
	var out []action
	add := func(title, keys string, icon *ui.SVG, run func()) {
		out = append(out, action{id: "command-" + title, title: title, keys: keys, icon: icon, run: run})
	}
	t := w.find(w.selected.Peek())
	add("New Tab", "⌘T", plusCircleIcon, func() { w.newTab(nil) })
	if t != nil {
		add("New Tab in “"+t.group.name.Peek()+"”", "⇧⌘T", plusCircleIcon, func() { w.newTab(t.group) })
	}
	add("New Window", "⌘N", plusCircleIcon, func() { newWindow() })
	add("Add Project…", "⌘O", folderAddIcon, w.chooseProject)
	if t != nil {
		add("Rename Tab", "", terminalIcon, func() { w.startRenaming(t) })
		add(pinLabel(t), "", pinIcon, func() { w.pin(t) })
		add(muteLabel(t), "", terminalIcon, func() { t.muted.Set(!t.muted.Peek()) })
		add("Copy Path", "", folderIcon, func() { copyPath(t.dir()) })
		add("Show in Finder", "", folderIcon, func() { showInFinder(t.dir()) })
		add("Clear Screen", "⌘K", terminalIcon, func() { t.focus.Peek().term.ClearScreen() })
		pane := t.focus.Peek()
		add("Find…", "⌘F", searchIcon, func() { w.startFind(pane) })
		add("Split Right", "⌘D", splitRightIcon, func() { w.splitPane(pane, false) })
		add("Split Down", "⇧⌘D", splitDownIcon, func() { w.splitPane(pane, true) })
		if len(t.panes()) > 1 {
			add(zoomLabel(t.zoomed.Peek()), "⇧⌘↩", zoomIcon, t.zoomPane)
			add("Close Pane", "⌘W", closeIcon, func() { w.requestClosePane(pane) })
		}
		add("Close Tab", "⌥⌘W", closeIcon, func() { w.requestClose(t.id) })
	}
	add(sidebarLabel(w.sidebar.Peek()), "⌘\\", sidebarIcon, w.toggleSidebar)
	add("Check for Updates…", "", searchIcon, updater.CheckForUpdates)
	add("Settings…", "⌘,", searchIcon, showSettings)
	add("Keyboard Shortcuts", "", searchIcon, func() { showSettingsPage("Shortcuts") })
	for i := range 3 {
		out[len(out)-1-i].icon = settingsIcon
	}
	for i, t := range w.ordered() {
		keys := ""
		if i < 8 {
			keys = fmt.Sprint("⌘", i+1)
		}
		out = append(out, action{
			id: "tab-" + t.id, title: "Go to " + t.name(), detail: t.group.name.Peek() + " · " + shortPath(t.dir()),
			keys: keys, icon: t.icon(), run: func() { w.show(t) },
		})
	}
	for _, g := range w.groups.Peek() {
		if g.isProject() {
			out = append(out, action{
				id: "project-" + g.id, title: "New Tab in Project " + g.name.Peek(), detail: shortPath(g.path),
				icon: folderIcon, run: func() { w.newTab(g) },
			})
		}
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
		text := title + " " + strings.ToLower(a.detail)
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
func (w *window) openPalette() { w.palette.Set(!w.palette.Peek()) }

// paletteView makes the Command Palette, a field over the actions that
// match it.
func (w *window) paletteView() {
	ui.DialogBase(w.palette, func(backdrop, panel ui.Element) {
		all := w.actions()
		query, chosen := ui.NewSignal(""), ui.NewSignal(0)
		found := func() []action { return matching(all, query.Get()) }
		run := func(a action) {
			w.palette.Set(false)
			// Once the palette has given the focus back.
			w.c.Post(a.run)
		}
		fade := ui.Animate(&ui.Transition{Animation: tooltipMotion, Opacity: true})
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.Padding(72, 16, 16, 16), fade, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
		panel.Label("Command Palette").Style(
			s.Width(paletteWidth), s.MaxWidth(s.Percent(100)), s.Radius(16), s.BorderWidth(1), s.Overflow(s.Clip),
			s.BorderColor(raisedBorder), s.Background(raisedColor),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.6))}),
			s.Direction(s.Vertical), s.Gap(0), s.Padding(0),
		)
		ui.Row().Style(s.Width(s.Fill), s.Height(48), s.Padding(0, 16, 0, 16), s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.TextColor(colorTertiary)).Children(func() {
			ui.Icon(searchIcon).Style(icon16, s.NoShrink(true))
			field := ui.TextInputBase(query).Placeholder("Search commands, tabs, and projects").OnTextKey(func(k ui.TextKey) bool {
				n := len(matching(all, query.Peek()))
				switch k.Key {
				case ui.KeyDown:
					if n > 0 {
						chosen.Set((chosen.Peek() + 1) % n)
					}
				case ui.KeyUp:
					if n > 0 {
						chosen.Set((chosen.Peek() + n - 1) % n)
					}
				case ui.KeyEscape:
					w.palette.Set(false)
				default:
					return false
				}
				return true
			}).OnSubmit(func() {
				if list := matching(all, query.Peek()); chosen.Peek() < len(list) {
					run(list[chosen.Peek()])
				}
			})
			field.Label("Search").Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.FixedLineHeight(20), s.TextColor(colorPrimary), s.PlaceholderColor(colorTertiary))
			field.Focus()
		})
		ui.Watch(query.Get, func(string, string) { chosen.Set(0) })
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(raisedBorder))
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(8), s.Gap(paletteGap), s.Overflow(s.Scroll),
			s.MaxHeight(16+paletteVisible*(paletteRow+paletteGap)+paletteRow/2),
		).Children(func() {
			ui.For(found, func(a action) string { return a.id }, func(a action) {
				isChosen := func() bool {
					list := found()
					return chosen.Get() < len(list) && list[chosen.Get()].id == a.id
				}
				row := ui.ButtonBase().KeepFocus().Label(a.title).Style(
					s.Width(s.Fill), s.Height(paletteRow), s.Padding(0, 8, 0, 8), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Direction(s.Horizontal), s.NoShrink(true),
					s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.Hover(s.Background(glassHover)),
					s.Dynamic(func() s.Attr {
						if isChosen() {
							return s.Of(s.Background(glassActive), s.TextColor(colorPrimary))
						}
						return s.TextColor(colorSecondary)
					}),
				).OnClick(func() { run(a) }).Children(func() {
					drawIcon(func() *ui.SVG { return a.icon }, 16)
					ui.Spans([]ui.Span{{Text: a.title}, {Text: "  " + a.detail, Style: s.TextColor(colorTertiary)}}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					if a.keys != "" {
						ui.Text(a.keys).Style(s.NoShrink(true), s.TextColor(colorTertiary))
					}
				})
				ui.Watch(isChosen, func(on, _ bool) {
					if on {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
			})
			ui.Show(func() bool { return len(found()) == 0 }, func() {
				ui.Text("No results").Style(s.Padding(6, 8, 6, 8), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorTertiary))
			})
		})
	})
}
