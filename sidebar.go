package main

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// groupGap is the room between groups, whose own rows are 2 apart.
const groupGap = 12

// The styles of the sidebar's rows.
var (
	// Sidebar Item: 28 high, round, Secondary text; Hover under the
	// pointer, Active when chosen, both with Primary text. The border is
	// for those who ask macOS for more contrast, and there for all, unseen.
	sidebarItem = s.Of(
		s.Width(s.Fill), s.Height(28), s.Radius(100), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Padding(3, 3, 3, 7), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
	// nestedItem sets the content of a group's tabs in from its title.
	nestedItem = s.Of(sidebarItem, s.Padding(3, 3, 3, 7+8))
	// Group Item: 24 high, Tertiary text, smaller and heavier than the
	// tabs' to read as their heading, on the grid of the Sidebar Item:
	// its title starts where a tab's icon does, and its buttons end where
	// a tab's does.
	groupItem = s.Of(
		s.Width(s.Fill), s.Height(24), s.Radius(100), s.Padding(2, 4, 2, 8), s.Gap(4), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(12), s.FontWeight(s.Semibold), s.FixedLineHeight(20),
	)
	// The buttons of an item take room and show while the pointer is over
	// it. The keyboard has the row's own keys and menu for them.
	itemButton = s.Of(
		s.Width(0), s.Height(20), s.Radius(100), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip),
		s.Opacity(0), s.GroupHover(s.Opacity(1), s.Width(20)),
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
	w.tooltip(b, label, keys)
}

// itemButton makes a small button at the end of an item, for its row's
// Group.
func (w *window) itemButton(icon *ui.SVG, label func() string, onClick func(), look ...s.Attr) {
	b := ui.Row().Role(ui.RoleButton).Label(label).KeepFocus().Style(itemButton, s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).OnClick(onClick)
	w.tooltip(b, label, "")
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
	w.iconButton(sidebarIcon, w.sidebarAction, "⌘B", w.toggleSidebar)
	w.iconButton(plusCircleIcon, always("New Session"), "⌘T", func() { w.newTab(nil) })
}

// sidebarView makes the sidebar: the groups between a header and a footer.
func (w *window) sidebarView() {
	bar := s.Of(
		s.Width(s.Fill), s.Padding(8, sidebarInset, 8, sidebarInset), s.Gap(6),
		s.Align(s.Center), s.Justify(s.End), s.NoShrink(true),
	)
	gone := s.Of(s.Collapse(true), s.Opacity(0))
	ui.Column().Style(
		s.Height(s.Fill), s.NoShrink(true), s.Enter(gone), s.Exit(gone), s.Dynamic(func() s.Attr {
			if w.resizing.Get() { // its edge is under the pointer
				return s.Width(w.sidebarSize())
			}
			return s.Of(s.Width(w.sidebarSize()), ui.Animate(slide))
		}),
	).Children(func() {
		ui.Row().DragWindow().Style(bar, s.Height(headerMiddle+16+8)) // windowActions are over it
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, sidebarInset, 8, sidebarInset), s.Gap(groupGap), s.Overflow(s.Scroll)).Role(ui.RoleTree).Label("Sessions").FocusGroup(ui.Vertical).Children(func() {
			ui.For(w.groups, func(g *group) string { return g.id }, w.groupView)
		})
		ui.Row().DragWindow().Style(bar, s.Height(footerHeight)).Children(func() {
			w.iconButton(commandIcon, always("Command Palette"), "⌘P", w.openPalette)
			ui.Box().Style(s.Grow(1))
			w.iconButton(folderAddIcon, always("Add Project"), "⌘O", w.chooseProject)
		})
	})
}

// groupView makes a group: its title, and its tabs while it is open.
func (w *window) groupView(g *group) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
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
	row := ui.Row().Group().KeepFocus().Focusable().FocusRingOffset(-1).Role(ui.RoleTreeItem).Level(1).Expanded(g.open).Label(func() string {
		return spoken(g.name.Get(), w.groupMark(g).String())
	}).Style(groupItem, s.Dynamic(func() s.Attr {
		return s.TextColor(w.look().tertiary)
	})).OnClick(toggle).OnKey(func(k ui.KeyEvent) bool {
		switch {
		case k.Mods != 0:
			return false
		case k.Key == ui.KeyLeft:
			g.open.Set(false)
		case k.Key == ui.KeyRight:
			g.open.Set(true)
		case k.Key == ui.KeyEscape:
			w.focusTerminal()
		default:
			return false
		}
		return true
	}).ContextMenu(func(m *ui.Menu) { w.groupMenu(m, g) })
	if g.isProject() {
		row.Description(shortPath(g.path))
		w.hint(row, always(shortPath(g.path)))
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
		ui.Text(g.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		w.markView(func() mark { return w.groupMark(g) })
		w.itemButton(plusCircleIcon, func() string { return "New Session in “" + g.name.Get() + "”" }, func() { w.newTab(g) })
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
			w.nameField("Session Name", before, t.renaming, nestedItem, func(name string) {
				// The name it has anyway is none of the user's: it goes on
				// following what runs.
				if name = strings.TrimSpace(name); name != before {
					t.custom.Set(name)
				}
			})
		}, func() { w.tabItem(t) })
	})
}

// spoken joins what assistive technology reads of a row, without the parts
// that are "".
func spoken(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", ")
}

// tabItem makes the Sidebar Item of t. With the keyboard's focus, Enter shows
// the tab, Delete closes it and Escape goes back to the terminal.
func (w *window) tabItem(t *tab) {
	chosen := func() bool { return w.selected.Get() == t.id }
	t.row = ui.Row().Group().KeepFocus().Focusable().FocusRingOffset(-1).Role(ui.RoleTreeItem).Level(2).AccessSelected(chosen).Label(func() string {
		pinned, muted, folder := "", "", ""
		if t.pinned.Get() {
			pinned = "Pinned"
		}
		if t.muted.Get() {
			muted = "Muted"
		}
		if dir := t.focus.Get().dir.Get(); dir != "" {
			folder = folderName(dir)
		}
		return spoken(t.name(), folder, t.mark().String(), pinned, muted)
	}).Style(nestedItem, s.Dynamic(func() s.Attr {
		lk := w.look()
		if !chosen() {
			return idle(lk)
		}
		outline := s.Transparent
		if w.contrast.Get() {
			outline = lk.outline
		}
		return s.Of(s.Background(lk.active), s.BorderColor(outline), s.TextColor(lk.primary))
	})).OnClick(func() {
		if w.selected.Peek() == t.id {
			w.focusTerminal()
			return
		}
		w.selected.Set(t.id)
	}).OnKey(func(k ui.KeyEvent) bool {
		switch {
		case k.Mods != 0:
			return false
		case k.Key == ui.KeyDelete, k.Key == ui.KeyBackspace:
			w.requestClose(t.id)
		case k.Key == ui.KeyEscape:
			w.focusTerminal()
		default:
			return false
		}
		return true
	}).ContextMenu(func(m *ui.Menu) { w.tabMenu(m, t) })
	w.tabTooltip(t.row, t)
	t.row.Children(func() {
		drawIcon(t.icon, 16)
		w.label(t.name, func() string { return t.focus.Get().dir.Get() }, folderName).Style(s.Grow(1))
		badge := func(on *ui.Signal[bool], icon *ui.SVG) {
			ui.Show(on, func() {
				ui.Icon(icon).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) }))
			})
		}
		badge(t.muted, mutedIcon)
		badge(t.pinned, pinIcon)
		w.markView(t.mark)
		w.itemButton(closeIcon, always("Close Session"), func() { w.requestClose(t.id) })
	})
}

// focusSidebar gives the keyboard's focus to the row of the tab shown, whose
// arrows go to the others.
func (w *window) focusSidebar() {
	t := w.find(w.selected.Peek())
	if t == nil {
		return
	}
	w.setSidebar(true)
	t.group.open.Set(true)
	// Once the row is there.
	w.c.Post(func() {
		if t.row.Valid() {
			t.row.Focus(ui.FocusOptions{FocusVisible: true})
		}
	})
}
