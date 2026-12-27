package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// How the interface moves: what answers the pointer at once, what comes and
// goes in the sidebar in time to follow it, and what is chosen as if it slid
// there. MyGo leaves the moves out while the user asks macOS for less motion.
var (
	settle = ui.CubicBezier(0.2, 0, 0, 1)
	ease   = ui.CubicBezier(0.4, 0, 0.1, 1) // as the sidebar

	// quick is a color or a small thing changing in its place.
	quick = &ui.Transition{Animation: ui.Animation{Duration: 130 * time.Millisecond, Ease: ui.EaseOut}, Colors: true, Opacity: true, Pose: true}
	// rowing is a row that takes a second line, or its colors.
	rowing = &ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Colors: true, Height: true}
	// turning is the chevron of a group.
	turning = &ui.Transition{Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: ease}, Pose: true}
	// folding is a row or a list of them making room, or giving it back.
	folding = &ui.Transition{Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: ease}, Opacity: true}
	// trading is folding for rows that trade places, which glide there. Only
	// then: what a list folding above moves goes with it, and would lag
	// behind if it glided too.
	trading = &ui.Transition{Animation: folding.Animation, Opacity: true, Position: true}
	// gliding is the pill of the chosen tab going from row to row.
	gliding = &ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.12}}, Match: chosenPill{}}

	// foldsAway has an element come and go with the room it takes.
	foldsAway = s.Of(ui.Animate(folding), s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)))
	// appear has a small element come in where it is.
	appear = s.Of(ui.Animate(quick), s.Enter(s.Opacity(0), s.Scale(0.7)))
	// raise has a dialog come forward, and step back sooner.
	raise = s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: settle}, Opacity: true, Pose: true, ExitDuration: 100 * time.Millisecond}),
		s.Enter(s.Opacity(0), s.Scale(0.97), s.Y(-6)), s.Exit(s.Opacity(0), s.Scale(0.98)),
	)
)

// chosenPill is what the pills of the chosen tabs have in common.
type chosenPill struct{}

// folds has a row or a list of them come and go with the room it takes, and
// glide to its place when the user moves it.
func (w *window) folds() s.Attr {
	return s.Of(foldsAway, s.Dynamic(func() s.Attr {
		if w.trading.Get() {
			return ui.Animate(trading)
		}
		return s.Attr{}
	}))
}

// trade has the rows glide to where the change that follows puts them.
func (w *window) trade() {
	w.trades++
	n := w.trades
	w.trading.Set(true)
	w.c.After(trading.Animation.Duration+60*time.Millisecond, func() {
		if n == w.trades {
			w.trading.Set(false)
		}
	})
}
