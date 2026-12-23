package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"relay/modules/tips"
)

// tooltips shows the tooltips of macOS, or is nil where it could not start.
var tooltips tips.Tooltips

func startTooltips() {
	t, err := tips.NewTooltips()
	if err != nil {
		return // the labels are there for assistive technology still
	}
	tooltips = t
}

// hint is what an element says while the pointer rests on it, "" for nothing.
type hint struct {
	el   ui.Element
	text func() string
}

// hints has macOS show the hint of the innermost element under the pointer.
type hints struct {
	w     *window
	under []*hint
	shown *hint
}

func (hs *hints) enter(h *hint) {
	if !slices.Contains(hs.under, h) {
		hs.under = append(hs.under, h)
	}
	hs.update()
}

func (hs *hints) leave(h *hint) {
	hs.under = slices.DeleteFunc(hs.under, func(o *hint) bool { return o == h })
	hs.update()
}

func (hs *hints) update() {
	var top *hint
	var least float32
	for _, h := range hs.under {
		if !h.el.Valid() || h.text() == "" {
			continue
		}
		b := h.el.Bounds()
		if size := b.W * b.H; top == nil || size < least {
			top, least = h, size
		}
	}
	if top == hs.shown {
		return
	}
	hs.shown = top
	switch {
	case tooltips == nil || hs.w.win == nil:
	case top == nil:
		tooltips.Hide()
	default:
		tooltips.Show(hs.w.win, top.el.Bounds(), top.text())
	}
}

// hint gives el a tooltip of what text says as the pointer comes to it. It
// takes el's OnHover.
func (w *window) hint(el ui.Element, text func() string) {
	h := &hint{el: el, text: text}
	el.OnHover(func(in bool) {
		if in {
			w.hints.enter(h)
		} else {
			w.hints.leave(h)
		}
	})
	ui.OnCleanup(func() { w.hints.leave(h) })
}

// tooltip gives a button a tooltip of its label, and of the keys that do the
// same unless they are "".
func (w *window) tooltip(el ui.Element, label func() string, keys string) {
	if keys == "" {
		w.hint(el, label)
		return
	}
	el.Description(keys)
	w.hint(el, func() string { return label() + " (" + keys + ")" })
}

// cutTooltip gives a text a tooltip of the whole of it while it is cut.
func (w *window) cutTooltip(el ui.Element, text func() string) {
	cut := el.Truncated()
	w.hint(el, func() string {
		if !cut.Peek() {
			return ""
		}
		return text()
	})
}

// tabTooltip gives a tab's row the whole of its name and folder, which the
// sidebar may cut, and what its mark means.
func (w *window) tabTooltip(row ui.Element, t *tab) {
	path := func() string { return shortPath(t.focus.Get().dir.Get()) }
	row.Description(path)
	w.hint(row, func() string {
		lines := []string{t.name(), path(), t.mark().String()}
		return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" }), "\n")
	})
}

// always returns a function returning text.
func always(text string) func() string { return func() string { return text } }
