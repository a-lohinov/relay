package main

import (
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The widths of the sidebar, in DIPs. The user drags its edge between the
// least and the most, which is a share of a narrow window.
const (
	sidebarUsual    = 240
	sidebarLeast    = 200
	sidebarMost     = 320
	sidebarMostPart = 0.3
	// sidebarPull is how far past the least width its edge hides it.
	sidebarPull = 24
	// sidebarWidthKey is the preference of its width, as last left.
	sidebarWidthKey = "sidebarWidth"
)

// handleStep is how far an arrow key moves a handle.
const handleStep = 10

// The pill of a handle, which grows as the pointer is right on it.
const (
	pillWidth  = 4
	pillLength = 48
	pillGrown  = 64
)

// handleLinger is how long a pill stays once the pointer has left its handle.
const handleLinger = 600 * time.Millisecond

// The coming and going of a pill, and its growing.
var (
	pillComes = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseInOut}
	pillGoes  = ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseInOut}
	pillGrows = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond}}
)

// handle is an edge that the user drags to resize what is beside it.
type handle struct {
	label string
	// vertical is whether it goes up and down, between one above the other.
	vertical bool
	// start is when a drag begins, move is how far it is from there now, and
	// end is when it is over. Any but move may be nil.
	start func()
	move  func(by float32)
	end   func()
	// reset is a double click.
	reset func()
	// hidden is whether what it resizes is not there, nil for never.
	hidden func() bool
}

// handleView makes h: room to grab, with a pill in its middle that shows while
// the pointer is in that room and a little after, and is longer while it is on
// the pill or holds it. Its style places it.
func (w *window) handleView(h handle) ui.Element {
	shown, onPill, held := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	over, stopTimer := false, func() {}
	stay := func() {
		stopTimer()
		shown.Set(true)
	}
	leave := func() {
		stay()
		stopTimer = w.c.After(handleLinger, func() { shown.Set(false) })
	}
	var from float32
	at := func(ev ui.PointerEvent) float32 {
		if h.vertical {
			return ev.Window.Y
		}
		return ev.Window.X
	}
	call := func(fn func()) {
		if fn != nil {
			fn()
		}
	}
	release := func() {
		if held.Peek() {
			held.Set(false)
			if !over {
				leave()
			}
			call(h.end)
		}
	}
	cursor := s.CursorResizeColumn
	if h.vertical {
		cursor = s.CursorResizeRow
	}
	el := ui.Row().Role(ui.RoleSplitter).Label(h.label).KeepFocus().Focusable().FocusRing(false).
		Style(s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Cursor(cursor)).
		OnHover(func(in bool) {
			if over = in; in {
				stay()
			} else {
				leave()
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks == 2 && h.reset != nil {
					h.reset()
					return
				}
				from = at(ev)
				held.Set(true)
				call(h.start)
			case ui.PointerMove:
				if held.Peek() {
					h.move(at(ev) - from)
				}
			case ui.PointerRelease, ui.PointerCancel:
				release()
			}
		})
	el.OnKey(func(k ui.KeyEvent) bool {
		back, on := ui.KeyLeft, ui.KeyRight
		if h.vertical {
			back, on = ui.KeyUp, ui.KeyDown
		}
		switch {
		case k.Mods != 0:
			return false
		case k.Key == back, k.Key == on:
			by := float32(handleStep)
			if k.Key == back {
				by = -by
			}
			call(h.start)
			h.move(by)
			call(h.end)
		case k.Key == ui.KeyEscape:
			w.focusTerminal()
		default:
			return false
		}
		return true
	})
	el.Children(func() {
		// As thick as the room to grab, for the pointer to find the pill.
		around := s.Of(s.Width(s.Fill), s.Height(pillGrown))
		if h.vertical {
			around = s.Of(s.Width(pillGrown), s.Height(s.Fill))
		}
		room := ui.Row().Style(around, s.NoShrink(true)).OnHover(func(in bool) { onPill.Set(in) })
		opacity := ui.NewAnimated(0, pillComes)
		ui.Watch(func() bool {
			return (held.Get() || shown.Get() || el.FocusVisible()) && (h.hidden == nil || !h.hidden())
		}, func(on, _ bool) {
			if on {
				opacity.Animate(1, pillComes)
			} else {
				opacity.Animate(0, pillGoes)
			}
		})
		long := ui.AnimateTo(func() float32 {
			if held.Get() || onPill.Get() {
				return pillGrown
			}
			return pillLength
		}, pillGrows)
		color := ui.AnimateColorTo(func() s.Color {
			if held.Get() {
				return w.look().primary
			}
			return w.look().tertiary
		}, pillComes)
		// Drawn rather than laid out, as the layout would have it grow a
		// whole pixel at a time.
		room.Draw(func(p *ui.Painter, r ui.Rect) {
			width, height := float32(pillWidth), long.Peek()
			if h.vertical {
				width, height = height, width
			}
			pill := ui.Rect{X: r.X + (r.W-width)/2, Y: r.Y + (r.H-height)/2, W: width, H: height}
			p.Fill(pill, color.Peek().Alpha(opacity.Peek()), pillWidth/2)
		})
		ui.Watch(func() [2]float32 { return [2]float32{opacity.Get(), long.Get()} }, func(_, _ [2]float32) { room.Repaint() })
		ui.Watch(color.Get, func(_, _ s.Color) { room.Repaint() })
	})
	ui.OnCleanup(func() {
		release()
		stopTimer()
	})
	return el
}

// savedSidebarWidth is the width that the user left the sidebar at last.
func savedSidebarWidth() float32 {
	width := float32(sidebarUsual)
	preferences.Get(sidebarWidthKey, &width)
	return min(max(width, sidebarLeast), sidebarMost)
}

// sidebarRoom is how wide the sidebar can be in a window of width, 0 for one
// whose size is not known yet.
func sidebarRoom(width float32) float32 {
	if width <= 0 {
		return sidebarMost
	}
	return max(min(sidebarMost, width*sidebarMostPart), sidebarLeast)
}

// sidebarSize is how wide the sidebar is while it shows.
func (w *window) sidebarSize() float32 {
	return min(max(w.sidebarWidth.Get(), sidebarLeast), sidebarRoom(w.c.Size().Get().Width))
}

// setSidebar shows or hides the sidebar. The terminals take the size they end
// with at once, so that their shells see one change of it rather than one a
// frame.
func (w *window) setSidebar(show bool) {
	if w.sidebar.Peek() == show {
		return
	}
	w.slides++
	turn := w.slides
	w.sliding.Set(true)
	w.sidebar.Set(show)
	w.c.After(sidebarMotion.Duration+60*time.Millisecond, func() {
		if w.slides == turn {
			w.sliding.Set(false)
		}
	})
}

// sidebarHandle makes the edge of the sidebar. Dragged past the least width
// it hides the sidebar, and back out it shows it again.
func (w *window) sidebarHandle() {
	// Its pill is midway between the rows of the sidebar, which end
	// sidebarInset before its edge, and the card, cardMargin after it.
	const width, middle = 14, (cardMargin - sidebarInset) / 2
	var from float32
	held := false
	h := w.handleView(handle{
		label:  "Sidebar Width",
		hidden: func() bool { return !w.sidebar.Get() },
		start: func() {
			held, from = true, w.sidebarSize()
			w.dragging.Set(true)
			w.resizing.Set(true)
		},
		move: func(by float32) {
			to := from + by
			if to < sidebarLeast-sidebarPull {
				if w.sidebar.Peek() {
					w.resizing.Set(false) // it goes as with its button
					w.folded = false
					w.setSidebar(false)
				}
				return
			}
			w.sidebarWidth.Set(min(max(to, sidebarLeast), sidebarRoom(w.c.Size().Get().Width)))
			if !w.sidebar.Peek() {
				w.setSidebar(true)
				// Once it is there it follows the pointer again.
				w.c.After(sidebarMotion.Duration, func() {
					if held && w.sidebar.Peek() {
						w.resizing.Set(true)
					}
				})
			}
		},
		end: func() {
			held = false
			w.resizing.Set(false)
			w.dragging.Set(false)
			w.keepSidebar()
		},
		reset: func() {
			w.sidebarWidth.Set(sidebarUsual)
			w.keepSidebar()
		},
	})
	h.Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(width), s.Dynamic(func() s.Attr {
		return s.X(w.sidebarSize() + middle - width/2)
	}))
}

// keepSidebar has new windows and the next launch take the sidebar as it is.
func (w *window) keepSidebar() {
	_ = preferences.Set(sidebarWidthKey, w.sidebarWidth.Peek())
	_ = preferences.Set(sidebarHiddenKey, !w.sidebar.Peek())
}
