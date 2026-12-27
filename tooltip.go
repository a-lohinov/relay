package main

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tipRadius rounds a tooltip, and the caps of keys 5 in from its border.
const tipRadius = 12

// tipLook is a tooltip: a small raised card, over what it explains.
var tipLook = s.Of(
	s.Direction(s.Vertical), s.MaxWidth(360), s.Padding(6, 11, 6, 11), s.Gap(0), s.Radius(tipRadius), s.BorderWidth(1), s.BorderColor(tipBorder), s.Background(tipColor),
	s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.45))}),
	s.FontSize(13), s.FontWeight(s.Medium), s.FixedLineHeight(20), s.TextColor(colorPrimary),
	ui.Animate(quick), s.Enter(s.Opacity(0), s.Scale(0.96)), s.Exit(s.Opacity(0)),
)

// besideRow is where the tooltips of the sidebar's rows go: over the card,
// not over the other rows.
var besideRow = ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 12}

// hint gives el a tooltip of the lines of what text says, or none while that
// is "". The first is what it is about.
func (w *window) hint(el ui.Element, text func() string) {
	ui.TooltipBase(el, text, func(tip ui.Element) {
		tip.Style(tipLook)
		for i, line := range strings.Split(ui.Untrack(text), "\n") {
			t := ui.Text(line).Style(s.MaxWidth(s.Percent(100)), s.MaxLines(3))
			if i > 0 {
				t.Style(s.FontWeight(s.Regular), s.TextColor(colorTertiary))
			}
		}
	})
}

// tooltip gives a button a tooltip of its label, and of the keys that do the
// same unless they are "".
func (w *window) tooltip(el ui.Element, label func() string, keys string) {
	if keys == "" {
		w.hint(el, label)
		return
	}
	ui.TooltipBase(el, func() string { return label() + " (" + keys + ")" }, func(tip ui.Element) {
		tip.Style(tipLook, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(5, 5, 5, 11))
		ui.Text(label).Style(s.SingleLine(true))
		keycaps(keys)
	})
}

// keycaps makes the keys of a shortcut, as "⇧⌘D", each on a cap of its own.
func keycaps(keys string) {
	ui.Row().AccessHidden(true).Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		for _, k := range splitKeys(keys) {
			ui.Row().Style(
				s.Height(20), s.MinWidth(20), s.Padding(0, 5, 0, 5), s.Radius(tipRadius-1-5), s.Align(s.Center), s.Justify(s.Center),
				s.BorderWidth(1), s.BorderColor(capBorder), s.Background(capColor),
			).Children(func() {
				ui.Text(k).Style(s.SingleLine(true), s.FontSize(11), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(colorSecondary))
			})
		}
	})
}

// splitKeys is the keys of a shortcut one by one: its modifiers, and the key
// they go with.
func splitKeys(keys string) []string {
	var out []string
	for i, r := range keys {
		if !strings.ContainsRune("⌃⌥⇧⌘", r) {
			return append(out, keys[i:])
		}
		out = append(out, string(r))
	}
	return out
}

// cutTooltip gives a text a tooltip of the whole of it while it is cut.
func (w *window) cutTooltip(el ui.Element, text func() string) {
	cut := el.Truncated()
	w.hint(el, func() string {
		if !cut.Get() {
			return ""
		}
		return text()
	})
}

// tabTooltip gives a tab's row the whole of its name and folder, which the
// sidebar may cut, and what its mark means.
func (w *window) tabTooltip(row ui.Element, t *tab) {
	w.hint(row, func() string {
		lines := []string{t.name(), shortPath(t.focus.Get().dir.Get()), t.said()}
		return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" }), "\n")
	})
	row.TooltipPlacement(besideRow)
}

// always returns a function returning text.
func always(text string) func() string { return func() string { return text } }
