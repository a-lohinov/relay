package main

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// groupGap is the room between groups, whose own rows are 4 apart.
const groupGap = 16

// The styles of the sidebar's rows.
var (
	// Sidebar Item: 32 high, round, Secondary text; Hover under the
	// pointer, Active with a border when chosen, both with Primary text.
	// The border is within the padding, and there for all, unseen.
	sidebarItem = s.Of(
		s.Width(s.Fill), s.Height(32), s.Radius(100), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Padding(5, 5, 5, 7), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
	// nestedItem sets the content of a group's tabs in from its title.
	nestedItem = s.Of(sidebarItem, s.Padding(5, 5, 5, 7+8))
	// Group Item: 28 high, Tertiary text, on the grid of the Sidebar Item:
	// its title starts where a tab's icon does, and its buttons end where
	// a tab's does.
	groupItem = s.Of(
		s.Width(s.Fill), s.Height(28), s.Padding(4, 6, 4, 8), s.Gap(4), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
	// The buttons of an item take room and show while the pointer is over
	// it.
	itemButton = s.Of(
		s.Width(0), s.Height(20), s.Radius(100), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip),
		s.Opacity(0), s.GroupHover(s.Opacity(1), s.Width(20)), s.GroupFocusWithin(s.Opacity(1), s.Width(20)),
		s.Hover(s.Background(glassActive), s.TextColor(colorPrimary)),
	)
)

// iconButton makes the design's Icon Button, whose tooltip has its label and
// keys.
func (w *window) iconButton(icon *ui.SVG, label func() string, keys string, onClick func()) {
	w.changingButton(func() *ui.SVG { return icon }, label, keys, onClick)
}

// changingButton is iconButton with an icon that changes.
func (w *window) changingButton(icon func() *ui.SVG, label func() string, keys string, onClick func()) {
	b := ui.ButtonBase().Label(label).KeepFocus().Style(iconButton, s.Dynamic(func() s.Attr { return idle(w.look()) })).
		OnClick(onClick).Children(func() { drawIcon(icon, 16) })
	tooltip(b, label, keys)
}

// itemButton makes a small button at the end of an item, for its row's
// Group.
func (w *window) itemButton(icon *ui.SVG, label func() string, onClick func(), look ...s.Attr) {
	b := ui.ButtonBase().Label(label).KeepFocus().Style(itemButton, s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).OnClick(onClick)
	tooltip(b, label, "")
	b.Children(func() { ui.Icon(icon).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.Of(look...)) })
}

// sidebarAction is what toggling the sidebar does now.
func (w *window) sidebarAction() string {
	return sidebarLabel(w.sidebar.Get())
}

// sidebarLabel names the command that hides the sidebar, or shows it.
func sidebarLabel(shown bool) string {
	if shown {
		return "Hide Sidebar"
	}
	return "Show Sidebar"
}

// windowActions makes the buttons beside the window's own: they are over
// the sidebar's header, or the card's while the sidebar is hidden.
func (w *window) windowActions() {
	w.iconButton(sidebarIcon, w.sidebarAction, "⌘\\", w.toggleSidebar)
	w.iconButton(plusCircleIcon, always("New Tab"), "⌘T", func() { w.newTab(nil) })
}

// sidebarView makes the sidebar: the groups between a header and a footer.
func (w *window) sidebarView() {
	bar := s.Of(
		s.Width(s.Fill), s.Height(headerHeight), s.Padding(8, 12, 8, 12), s.Gap(6),
		s.Align(s.Center), s.Justify(s.End), s.NoShrink(true),
	)
	gone := s.Of(s.Collapse(true), s.Opacity(0))
	ui.Column().Style(
		s.Width(sidebarWidth), s.Height(s.Fill), s.NoShrink(true), ui.Animate(slide), s.Enter(gone), s.Exit(gone),
	).Children(func() {
		ui.Row().DragWindow().Style(bar) // windowActions are over it
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 12, 8, 12), s.Gap(groupGap), s.Overflow(s.Scroll)).Children(func() {
			ui.For(w.groups, func(g *group) string { return g.id }, w.groupView)
		})
		ui.Row().DragWindow().Style(bar).Children(func() {
			w.iconButton(searchIcon, always("Command Palette"), "⇧⌘P", w.openPalette)
			ui.Box().Style(s.Grow(1))
			w.iconButton(folderAddIcon, always("Add Project"), "⌘O", w.chooseProject)
		})
	})
}

// groupView makes a group: its title, and its tabs while it is open.
func (w *window) groupView(g *group) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Show(g.renaming, func() {
			w.nameField("Group Name", g.name.Peek(), g.renaming, groupItem, func(name string) { w.rename(g, name) })
		}, func() { w.groupTitle(g) })
		ui.Show(g.open, func() { w.tabList(g) })
	})
}

// groupTitle makes the Group Item of g. A click on it opens and closes the
// group, as its chevron does.
func (w *window) groupTitle(g *group) {
	toggle := func() { g.open.Set(!g.open.Peek()) }
	row := ui.Row().Group().KeepFocus().Label(g.name).Style(groupItem, s.Dynamic(func() s.Attr {
		return s.TextColor(w.look().tertiary)
	})).OnClick(toggle).ContextMenu(func(m *ui.Menu) { w.groupMenu(m, g) })
	if g.isProject() {
		tooltip(row, always(shortPath(g.path)), "")
	}
	row.Children(func() {
		ui.Show(func() bool { return g.color.Get() != "" }, func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(100), s.NoShrink(true), s.Margin(0, 2, 0, 0), s.Dynamic(func() s.Attr {
				for _, c := range groupColors {
					if c.name == g.color.Get() {
						return s.Background(c.color)
					}
				}
				return s.Attr{}
			}))
		})
		ui.Text(g.name).Style(s.Grow(1), s.SingleLine(true))
		w.itemButton(plusCircleIcon, func() string { return "New Tab in “" + g.name.Get() + "”" }, func() { w.newTab(g) })
		w.itemButton(chevronDownIcon, func() string {
			if g.open.Get() {
				return "Collapse Group"
			}
			return "Expand Group"
		}, toggle, s.Dynamic(func() s.Attr {
			if g.open.Get() {
				return s.Attr{}
			}
			return s.Rotate(-90)
		}))
	})
}

// nameField makes the field renaming a group or a tab, in place of its row
// while renaming is on. Enter and leaving the field keep the name, Escape
// does not.
func (w *window) nameField(label, now string, renaming *ui.Signal[bool], row s.Attr, keep func(name string)) {
	name := ui.NewSignal(now)
	done := func(kept bool) {
		if !renaming.Peek() {
			return // the field losing the focus as it goes
		}
		renaming.Set(false)
		if kept {
			keep(name.Peek())
		}
	}
	finish := func(kept bool) {
		done(kept)
		w.focusTerminal()
	}
	field := ui.TextInputBase(name).OnSubmit(func() { finish(true) }).OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEscape {
			return false
		}
		finish(false)
		return true
	})
	field.Label(label).Style(row, s.Radius(100), s.TextColor(colorPrimary), s.Dynamic(func() s.Attr {
		return s.Background(w.look().active)
	})).OnFocus(func(on bool) {
		if !on {
			done(true)
		}
	})
	field.Focus()
	field.SetTextSelection(0, math.MaxInt32)
}

// tabList makes the Sidebar Items of the tabs in g.
func (w *window) tabList(g *group) {
	ui.For(func() []*tab { return tabsIn(w.tabs.Get(), g) }, func(t *tab) string { return t.id }, func(t *tab) {
		ui.Show(t.renaming, func() {
			before := t.name()
			w.nameField("Tab Name", before, t.renaming, nestedItem, func(name string) {
				// The name it has anyway is none of the user's: it goes on
				// following what runs.
				if name = strings.TrimSpace(name); name != before {
					t.custom.Set(name)
				}
			})
		}, func() { w.tabItem(t) })
	})
}

// tabItem makes the Sidebar Item of t.
func (w *window) tabItem(t *tab) {
	ui.Row().Group().Label(t.name).KeepFocus().Style(nestedItem, s.Dynamic(func() s.Attr {
		if lk := w.look(); w.selected.Get() == t.id {
			return s.Of(s.Background(lk.active), s.BorderColor(lk.outline), s.TextColor(lk.primary))
		}
		return idle(w.look())
	})).OnClick(func() { w.selected.Set(t.id) }).ContextMenu(func(m *ui.Menu) { w.tabMenu(m, t) }).Children(func() {
		drawIcon(func() *ui.SVG {
			icon := t.icon()
			if t.pinned.Get() && icon == terminalIcon {
				return pinIcon
			}
			return icon
		}, 16)
		w.label(t, folderName).Style(s.Grow(1))
		// Unread: a dot where Close comes under the pointer.
		ui.Show(t.unread, func() {
			ui.Box().Label("Unread").Style(s.Width(6), s.Height(6), s.Margin(0, 7, 0, 0), s.Radius(100), s.NoShrink(true), s.Background(s.Palette.Accent), s.GroupHover(s.Collapse(true)))
		})
		w.itemButton(closeIcon, always("Close Tab"), func() { w.requestClose(t.id) })
	})
}
