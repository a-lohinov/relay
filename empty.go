package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The layout of the empty state, in DIPs.
const (
	emptyPadding  = 24
	emptyGap      = 32
	wordWidth     = 440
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

// emptyView is what the card shows with no tab open: RELAY in ASCII, which
// answers the pointer, quick commands and the projects used last.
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
		{plusCircleIcon, "New Session", "⌘T", func() { w.newTab(nil) }},
		{folderAddIcon, "Add Project…", "⌘O", w.chooseProject},
		{commandIcon, "Command Palette", "⌘P", w.openPalette},
		{settingsIcon, "Settings…", "⌘,", showSettings},
	}
	rows := len(commands)
	if len(projects) > 0 {
		rows += 1 + len(projects) // with their title
	}
	commandsHeight := float32(rows*(commandHeight+commandGap) - commandGap)
	field := newASCIIField()
	full := field.word.height(wordWidth)

	ui.Column().Style(fill, s.Padding(emptyPadding), s.Gap(emptyGap), s.Align(s.Center), s.Justify(s.Center)).
		OnPointerMove(field.moveTo).
		OnHover(func(in bool) {
			if !in {
				field.leave()
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 {
				field.click(ev.X, ev.Y)
			}
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			// The boxes laid out below: the word gives its height up first
			// in a small window.
			h := min(max(r.H-2*emptyPadding-emptyGap-commandsHeight, 0), full)
			y := r.Y + (r.H-h-emptyGap-commandsHeight)/2
			width := min(wordWidth*h/full, r.W-2*emptyPadding)
			var word ui.Rect
			if width > 160 {
				wh := field.word.height(width)
				word = ui.Rect{X: r.X + (r.W-width)/2, Y: y + (h-wh)/2, W: width, H: wh}
			}
			quiet := ui.Rect{X: r.X + (r.W-commandsWidth)/2, Y: y + h + emptyGap, W: commandsWidth, H: commandsHeight}
			field.draw(p, r, word, quiet, colorPrimary)
		}).
		Children(func() {
			ui.Box().Label(appName).Style(s.Width(1), s.Height(full), s.MinHeight(0))
			ui.Column().Style(s.Width(commandsWidth), s.Gap(commandGap), s.NoShrink(true)).Children(func() {
				for _, c := range commands {
					w.commandView(c)
				}
				if len(projects) == 0 {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(commandHeight), s.Padding(0, 12, 4, 12), s.Align(s.End), s.NoShrink(true)).Children(func() {
					ui.Text("Recent Projects").Role(ui.RoleHeading).Level(2).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.FixedLineHeight(16), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) }))
				})
				for _, c := range projects {
					w.commandView(c)
				}
			})
		})
}

// commandView makes the row of c.
func (w *window) commandView(c command) {
	ui.ButtonBase().Label(c.label).Style(commandItem, s.Dynamic(func() s.Attr { return idle(w.look()) })).
		OnClick(c.run).Children(func() {
		ui.Icon(c.icon).Style(icon16, s.NoShrink(true))
		ui.Text(c.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Text(c.detail).Style(s.MinWidth(0), s.MaxWidth(150), s.SingleLine(true), s.FontWeight(s.Regular), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).TruncateStart()
	})
}

// commandItem is a quick command, as an item of the sidebar.
var commandItem = s.Of(
	s.Width(s.Fill), s.Height(commandHeight), s.Radius(100), s.Padding(6, 12, 6, 12), s.Gap(8), s.Align(s.Center), s.Direction(s.Horizontal),
	s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
)
