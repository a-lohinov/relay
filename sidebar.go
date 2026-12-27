package main

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sidebar's measures: the rows are itemHeight high and itemGap apart, those
// of a group titleGap under its title, and groups groupGap apart. A row has
// three columns: icons, as far from its start as from its top, labels, and
// marks, endColumn wide.
// The middles of the first and the last are those of the buttons over and
// under the rows.
const (
	itemHeight  = 32
	groupHeight = 24
	itemGap     = 2
	titleGap    = 4
	itemInset   = 8
	labelGap    = 8
	endColumn   = 24
	endInset    = (itemHeight - endColumn) / 2
	groupGap    = 4
)

// The styles of the sidebar's rows.
var (
	// Sidebar Item: round, Secondary text; Hover under the pointer, and over
	// a pill of its own when chosen (see chosenView), both with Primary text.
	sidebarItem = s.Of(
		s.Width(s.Fill), s.Height(itemHeight), s.Radius(itemHeight/2), s.Padding(0, endInset, 0, itemInset), s.Gap(labelGap), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
	// tallItem has a second line, under the name, of what its program says.
	// Its corners are those of the others.
	tallItem = s.Height(48)
	// Group Item: groupHeight high, Tertiary text or of the group's color,
	// smaller than the tabs' to read as their heading. It begins
	// where their icons do.
	groupItem = s.Of(
		s.Width(s.Fill), s.Height(groupHeight), s.Radius(groupHeight/2), s.Padding(0, endInset, 0, itemInset), s.Gap(0), s.Align(s.Center), s.NoShrink(true),
		s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(20),
	)
	// The buttons of an item take room and show while the pointer is over
	// it, and light up under it themselves. The keyboard has the row's own
	// keys and menu for them.
	itemButton = s.Of(
		s.Width(0), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip),
		s.Opacity(0), s.GroupHover(s.Opacity(1), s.Width(24)), ui.Animate(quick),
		s.Hover(s.TextColor(colorPrimary)),
	)
)

// iconButton makes the design's Icon Button, whose tooltip has its label and
// keys.
func (w *window) iconButton(icon *ui.SVG, label func() string, keys string, onClick func()) ui.Element {
	return w.changingButton(func() *ui.SVG { return icon }, label, keys, onClick)
}

// changingButton is iconButton with an icon that changes.
func (w *window) changingButton(icon func() *ui.SVG, label func() string, keys string, onClick func()) ui.Element {
	b := ui.ButtonBase().Label(label).KeepFocus().Style(iconButton, s.Dynamic(func() s.Attr { return idle(w.look()) })).
		OnClick(onClick)
	b.Children(func() { drawIcon(icon, iconSize, under(b)) })
	w.tooltip(b, label, keys)
	return b
}

// itemButton makes a small button at the end of an item, for its row's
// Group. Its tooltip has its label and keys.
func (w *window) itemButton(icon *ui.SVG, label func() string, keys string, onClick func(), look ...s.Attr) {
	b := ui.Row().Role(ui.RoleButton).Label(label).KeepFocus().Style(itemButton, s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) })).OnClick(onClick)
	w.tooltip(b, label, keys)
	b.Children(func() {
		ui.Box().Style(s.NoShrink(true), s.Of(look...)).Children(func() { drawIcon(func() *ui.SVG { return icon }, iconSize, under(b)) })
	})
}

// itemEnd makes the last column of an item: what it shows at rest and, in its
// place under the pointer, its button.
func (w *window) itemEnd(rest, button func()) {
	ui.Row().Style(s.Width(endColumn), s.Height(endColumn), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		rest()
		ui.Row().Style(s.Position(s.Absolute), s.Right(0), s.Top(0)).Children(button)
	})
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
	w.iconButton(plusIcon, always("New Tab"), "⌘T", func() { w.newTab(nil) }).ContextMenu(w.newMenu)
}

// sidebarView makes the sidebar: the groups between a header and a footer.
func (w *window) sidebarView() {
	bar := s.Of(
		s.Width(s.Fill), s.Padding(8, sidebarEnd, 8, sidebarInset), s.Gap(6),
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
		list := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, sidebarEnd, 8, sidebarInset), s.Overflow(s.Scroll)).Role(ui.RoleTree).Label("Tabs").FocusGroup(ui.Vertical).ContextMenu(w.newMenu)
		w.takesRows(list)
		list.Children(func() {
			ui.For(w.groups, func(g *group) string { return g.id }, w.groupView)
			ui.Box().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() { w.slotLine(slot{}, -groupGap/2-1) })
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
	ui.Column().Style(s.Width(s.Fill), s.PaddingBottom(groupGap), s.NoShrink(true), w.folds(), w.stays(g)).Children(func() {
		w.slotLine(slot{group: g}, -groupGap/2-1)
		ui.Show(g.renaming, func() {
			w.nameField("Session Name", g.name.Peek(), g.renaming, groupItem, func(name string) { w.rename(g, name) })
		}, func() { w.groupTitle(g) })
		ui.Show(g.open, func() {
			// Each tab has its gap over it. A group without tabs is as high open
			// as closed.
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), w.folds(), s.Dynamic(func() s.Attr {
				if len(tabsIn(w.tabs.Get(), g)) == 0 {
					return s.Attr{}
				}
				return s.PaddingTop(titleGap - itemGap)
			})).Children(func() {
				w.tabList(g)
				ui.Box().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() { w.slotLine(slot{tab: true, group: g}, 0) })
			})
		})
	})
}

// groupTitle makes the Group Item of g. A click on it opens and closes the
// group, as its chevron does.
func (w *window) groupTitle(g *group) {
	toggle := func() { g.open.Set(!g.open.Peek()) }
	// The title is all that a color of the group's changes.
	color := func() s.Color {
		for _, c := range groupColors {
			if c.name == g.color.Get() {
				return c.color
			}
		}
		return w.look().tertiary
	}
	row := ui.Row().Group().KeepFocus().Focusable().FocusRingOffset(-1).Role(ui.RoleTreeItem).Level(1).Expanded(g.open).Label(func() string {
		return spoken(g.name.Get(), w.groupMark(g).String())
	}).Style(groupItem, ui.Animate(quick), s.Dynamic(func() s.Attr { return s.TextColor(color()) })).OnClick(toggle).OnKey(func(k ui.KeyEvent) bool {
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
	g.row = row
	w.dragged(row, g)
	// A closed group lights up for the tab that would go into it.
	row.Style(s.Dynamic(func() s.Attr {
		if !g.open.Get() && w.slotted(slot{tab: true, group: g}) {
			return s.Background(w.look().active)
		}
		return s.Attr{}
	}))
	if g.isProject() {
		w.hint(row, func() string { return g.name.Get() + "\n" + shortPath(g.path) })
		row.TooltipPlacement(besideRow)
	}
	row.Children(func() {
		ui.Text(g.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		w.itemButton(plusCircleIcon, always("New Tab"), "⌘T", func() { w.newTab(g) })
		w.itemEnd(func() { w.markView(func() mark { return w.groupMark(g) }, func() int { return unknown }) }, func() {
			w.itemButton(chevronDownIcon, func() string {
				if g.open.Get() {
					return "Collapse Tabs"
				}
				return "Expand Tabs"
			}, "", toggle, s.Dynamic(func() s.Attr {
				if g.open.Get() {
					return s.Rotate(0)
				}
				return s.Rotate(-90)
			}), ui.Animate(turning))
		})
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
		ui.Column().Style(s.Width(s.Fill), s.PaddingTop(itemGap), s.NoShrink(true), w.folds(), w.stays(t)).Children(func() {
			w.slotLine(slot{tab: true, group: g, before: t}, 0)
			ui.Show(t.renaming, func() {
				before := t.name()
				w.nameField("Tab Name", before, t.renaming, sidebarItem, func(name string) {
					// The name it has anyway is none of the user's: it goes on
					// following what runs.
					if name = strings.TrimSpace(name); name != before {
						t.custom.Set(name)
					}
				})
			}, func() { w.tabItem(t) })
		})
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
		return spoken(t.name(), folder, t.said(), pinned, muted)
	}).Style(sidebarItem, ui.Animate(rowing), s.Dynamic(func() s.Attr {
		if t.report().String() == "" {
			return s.Attr{}
		}
		return tallItem
	}), s.Dynamic(func() s.Attr {
		lk := w.look()
		if !chosen() {
			return s.Of(s.TextColor(lk.secondary), s.Hover(s.Background(lk.hover), s.TextColor(colorPrimary)))
		}
		return s.TextColor(lk.primary)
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
	w.dragged(t.row, t)
	w.tabTooltip(t.row, t)
	t.row.Children(func() {
		ui.Show(chosen, w.chosenView)
		// The column of the icons is as wide as a logo: a spark is about as wide,
		// but what flies around it reaches past that.
		ui.Row().Style(s.Width(logoSize), s.Height(programHeight), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Position(s.Absolute), s.Left(-(programWidth-logoSize)/2), s.Top(0)).Children(func() {
				drawProgram(t.icon, func() mood { return t.focus.Get().moodOf(t.unread.Get()) })
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
			w.label(t.name, func() string { return t.focus.Get().dir.Get() }, folderName).Style(s.Width(s.Fill)).
				// The row drags by it: spans take the presses for their links.
				HitTest(func(_, _ float32, _ ui.Rect) bool { return false })
			ui.Show(func() bool { return t.report().String() != "" }, func() {
				ui.Text(func() string { return t.report().String() }).Style(s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Regular), s.FixedLineHeight(16), s.FontFeatures("tnum"), ui.Animate(quick), s.Enter(s.Opacity(0)), s.Dynamic(func() s.Attr {
					switch t.report().state {
					case agentBlocked:
						return s.TextColor(colorNeeds)
					case agentFailed:
						return s.TextColor(colorFailed)
					}
					return s.TextColor(w.look().tertiary)
				}))
			})
		})
		// The last column has the first of these that there is, and the others
		// are before it.
		marked := func() bool { return t.mark() != markNone }
		badge := func(on func() bool, icon *ui.SVG, look ...s.Attr) {
			ui.Show(on, func() {
				ui.Icon(icon).Style(icon16, s.NoShrink(true), s.Dynamic(func() s.Attr { return s.TextColor(w.look().tertiary) }), s.Of(look...))
			})
		}
		badge(func() bool { return t.pinned.Get() && (t.muted.Get() || marked()) }, pinIcon)
		badge(func() bool { return t.muted.Get() && marked() }, mutedIcon)
		w.itemEnd(func() {
			hides := s.GroupHover(s.Opacity(0))
			badge(func() bool { return t.muted.Get() && !marked() }, mutedIcon, hides)
			badge(func() bool { return t.pinned.Get() && !t.muted.Get() && !marked() }, pinIcon, hides)
			w.markView(t.mark, func() int { return t.report().progress })
		}, func() {
			w.itemButton(closeIcon, always("Close Tab"), "", func() { w.requestClose(t.id) })
		})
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
