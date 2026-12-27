package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The layout of the empty state, in DIPs.
const (
	emptyPadding  = 24
	commandsWidth = 320
	commandHeight = 32
	commandGap    = 4
	// recentShown is how many projects it offers, in a window at least
	// recentHeight high.
	recentShown  = 3
	recentHeight = 560
)

// command is a quick command of the empty state.
type command struct {
	icon  *ui.SVG
	label string
	// detail ends it: its keys, or the folder of a project.
	detail string
	run    func()
}

// emptyView is what the card shows with no tab open: quick commands and the
// projects used last, over a sky.
func (w *window) emptyView() {
	size := w.c.Size()
	// The projects' names are in the key, for the view to follow them.
	ui.DynamicOn(func() string {
		key := ""
		if size.Get().Height >= recentHeight {
			for _, g := range w.recentProjects(recentShown) {
				key += g.id + "\x00" + g.name.Get() + "\x00"
			}
		}
		return key
	}, func(key string) {
		var projects []command
		if key != "" {
			for _, g := range w.recentProjects(recentShown) {
				projects = append(projects, command{folderIcon, g.name.Peek(), shortPath(g.path), func() { w.newTab(g) }})
			}
		}
		w.startView(projects)
	})
}

// startView is emptyView with projects.
func (w *window) startView(projects []command) {
	commands := []command{
		{plusIcon, "New Tab", "⌘T", func() { w.newTab(nil) }},
		{folderAddIcon, "Add Project…", "⌘O", w.chooseProject},
		{commandIcon, "Command Palette", "⌘P", w.openPalette},
		{settingsIcon, "Settings…", "⌘,", showSettings},
	}
	rows := len(commands)
	if len(projects) > 0 {
		rows += 1 + len(projects) // with their title
	}
	commandsHeight := float32(rows*(commandHeight+commandGap) - commandGap)
	back := newSky()
	active := w.c.WindowActive()

	view := ui.Column().Style(fill, s.Padding(emptyPadding), s.Align(s.Center), s.Justify(s.Center)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			back.draw(p, r, ui.Point{X: commandsWidth, Y: commandsHeight}, p.Theme().Dark, active.Peek())
		}).
		Children(func() {
			ui.Column().Style(s.Width(commandsWidth), s.Gap(commandGap), s.NoShrink(true)).Children(func() {
				for _, c := range commands {
					w.commandView(c)
				}
				if len(projects) == 0 {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(commandHeight), s.Padding(0, 12, 4, 12), s.Align(s.End), s.NoShrink(true)).Children(func() {
					ui.Text("Recent Projects").Role(ui.RoleHeading).Level(2).Style(s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) }))
				})
				for _, c := range projects {
					w.commandView(c)
				}
			})
		})
	ui.Watch(active.Get, func(_, _ bool) { view.Repaint() })
}

// commandView makes the row of c.
func (w *window) commandView(c command) {
	b := ui.ButtonBase().Label(c.label).Style(commandItem, s.Dynamic(func() s.Attr { return idle(w.look()) })).
		OnClick(c.run)
	b.Children(func() {
		drawIcon(func() *ui.SVG { return c.icon }, iconSize, under(b))
		ui.Text(c.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Text(c.detail).Style(s.MinWidth(0), s.MaxWidth(150), s.SingleLine(true), s.FontWeight(s.Regular), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).TruncateStart()
	})
}

// commandItem is a quick command, as an item of the sidebar.
var commandItem = s.Of(
	s.Width(s.Fill), s.Height(commandHeight), s.Radius(100), s.Padding(6, 12, 6, 12), s.Gap(8), s.Align(s.Center), s.Direction(s.Horizontal),
	s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
)
