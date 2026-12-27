package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// find is the search in a pane.
type find struct {
	open  *ui.Signal[bool]
	query *ui.Signal[string]
	// status is how the search goes.
	status *ui.Signal[terminal.SearchStatus]
	// field is the find bar's while it shows.
	field *ui.TextInputElement
}

func newFind() find {
	return find{open: ui.NewSignal(false), query: ui.NewSignal(""), status: ui.NewSignal(terminal.SearchStatus{})}
}

// startFind shows p's find bar, with its last query selected.
func (w *window) startFind(p *pane) {
	p.find.open.Set(true)
	p.find.focus()
}

func (f *find) focus() {
	if f.field != nil && f.field.Valid() {
		f.field.Focus()
		f.field.SetTextSelection(0, math.MaxInt32)
	}
}

// endFind hides p's find bar and gives its terminal the focus.
func (w *window) endFind(p *pane) {
	p.find.open.Set(false)
	p.term.EndSearch()
	w.focusPane(p)
}

// findNext goes to the next match, up toward older output as in Ghostty,
// or back.
func (p *pane) findNext(back bool) {
	if back {
		p.term.SearchPrevious()
	} else {
		p.term.SearchNext()
	}
}

// found says how the search goes, as "1 of 3".
func found(st terminal.SearchStatus) string {
	switch {
	case st.Text == "":
		return ""
	case st.Total > 0:
		return fmt.Sprintf("%d of %d", st.Selected, st.Total)
	case st.Searching:
		return "Searching…"
	}
	return "No matches"
}

// findButton is a button of the find bar.
var findButton = s.Of(s.Width(28), s.Height(28), s.Radius(100), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))

// findBar makes p's find bar, over the end of its first lines.
func (w *window) findBar(p *pane) {
	f := &p.find
	ui.Row().Label("Find").Style(
		s.Position(s.Absolute), s.Top(4), s.Right(12), s.Width(320), s.MaxWidth(s.Percent(100)), s.Height(36), s.Padding(3, 3, 3, 11), s.Gap(2), s.Align(s.Center),
		s.Radius(100), s.BorderWidth(1), s.BorderColor(raisedBorder), s.Background(raisedColor), s.Overflow(s.Clip),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.5))}),
		s.FontSize(13), s.FixedLineHeight(20), s.TextColor(colorTertiary), ui.Animate(quick), s.Enter(s.Opacity(0), s.Y(-8)), s.Exit(s.Opacity(0), s.Y(-8)),
	).Children(func() {
		stillIcon(searchIcon)
		f.field = ui.TextInputBase(f.query).Placeholder("Find").OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEscape:
				w.endFind(p)
			case k.Key == ui.KeyEnter && k.Mods&ui.Shift != 0:
				p.findNext(true)
			default:
				return false
			}
			return true
		}).OnSubmit(func() { p.findNext(false) })
		f.field.OnFocus(func(on bool) {
			if on {
				p.tab.focus.Set(p)
			}
		})
		f.field.Label("Find").Style(s.Grow(1), s.MinWidth(0), s.Margin(0, 4, 0, 4), s.TextColor(colorPrimary), s.PlaceholderColor(colorTertiary))
		ui.Text(func() string { return found(f.status.Get()) }).Style(s.NoShrink(true), s.SingleLine(true), s.FontFeatures("tnum"), s.Margin(0, 4, 0, 0))
		button := func(icon *ui.SVG, label, keys string, onClick func(), look ...s.Attr) {
			b := ui.ButtonBase().Label(label).KeepFocus().Style(findButton, s.Hover(s.Background(glassHover), s.TextColor(colorPrimary))).OnClick(onClick)
			w.tooltip(b, always(label), keys)
			b.Children(func() {
				ui.Box().Style(s.Of(look...)).Children(func() { drawIcon(func() *ui.SVG { return icon }, iconSize, under(b)) })
			})
		}
		button(chevronDownIcon, "Find Next", "⌘G", func() { p.findNext(false) }, s.Rotate(180))
		button(chevronDownIcon, "Find Previous", "⇧⌘G", func() { p.findNext(true) })
		button(closeIcon, "Close", "esc", func() { w.endFind(p) })
	})
	ui.Watch(f.query.Get, func(text, _ string) { p.term.Search(text) })
	f.focus()
}
