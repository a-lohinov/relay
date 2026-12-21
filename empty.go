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
	commandsWidth = 280
	commandHeight = 32
	commandGap    = 4
)

// command is a quick command of the empty state.
type command struct {
	label func() string
	keys  string
	run   func()
}

// emptyView is what the card shows with no tab open: RELAY in ASCII, which
// answers the pointer, and quick commands.
func (w *window) emptyView() {
	commands := []command{
		{always("New Tab"), "⌘T", func() { w.newTab(nil) }},
		{always("Add Project…"), "⌘O", w.chooseProject},
		{always("Command Palette"), "⇧⌘P", w.openPalette},
		{w.sidebarAction, "⌘\\", w.toggleSidebar},
		{always("Settings…"), "⌘,", showSettings},
	}
	commandsHeight := float32(len(commands)*(commandHeight+commandGap) - commandGap)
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
					ui.ButtonBase().Label(c.label).Style(commandItem, s.Dynamic(func() s.Attr { return idle(w.look()) })).
						OnClick(c.run).Children(func() {
						ui.Text(c.label).Style(s.Grow(1), s.SingleLine(true))
						ui.Text(c.keys).Style(s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) }))
					})
				}
			})
		})
}

// commandItem is a quick command, as a Sidebar Item without an icon.
var commandItem = s.Of(
	s.Width(s.Fill), s.Height(commandHeight), s.Radius(100), s.Padding(6, 12, 6, 12), s.Gap(12), s.Align(s.Center),
	s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
)
