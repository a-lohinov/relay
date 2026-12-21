package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// usageTip shows what a ring says while the pointer rests on it. It is a
// window of its own: the rings are at the window's corner, where a tooltip
// inside of it has no room to be centered over them.
type usageTip struct {
	w     *window
	timer *time.Timer
	win   *mygo.Window
	// turn tells the pointer's visits apart.
	turn int
}

const usageTipDelay = 400 * time.Millisecond

// over shows the tip of u over el after a moment.
func (t *usageTip) over(el ui.Element, u usage) {
	t.hide()
	turn := t.turn
	t.timer = time.AfterFunc(usageTipDelay, func() {
		t.w.c.Post(func() {
			if t.turn == turn && el.Valid() {
				t.show(el.Bounds(), u)
			}
		})
	})
}

func (t *usageTip) show(at ui.Rect, u usage) {
	x, y := math.Floor(float64(at.X)), math.Floor(float64(at.Y))
	t.win = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:    t.w.win,
		Anchor:    mygo.Rectangle{X: int(x), Y: int(y), Width: int(math.Round(float64(at.W))), Height: int(math.Round(float64(at.H)))},
		Placement: mygo.PlacementTop, Gap: 8,
		FitContent: true, Hidden: true, Shadow: true, CornerRadius: 8,
		Content: ui.View(func() { usageTipView(u) }),
	})
	t.win.ShowInactive()
}

// hide takes the tip away, or keeps it from coming.
func (t *usageTip) hide() {
	t.turn++
	if t.timer != nil {
		t.timer.Stop()
	}
	if t.win != nil {
		t.win.Destroy()
		t.win = nil
	}
}

// usageTipView makes the content of the tip of u, in the look of tooltips,
// whose border and shadow the system draws.
func usageTipView(u usage) {
	ui.Current().Root().Style(s.Background(raisedColor))
	ui.Column().Style(
		s.Padding(6, 10, 6, 10), s.Gap(2), s.Align(s.Center),
		s.FontSize(12), s.FontWeight(s.Medium), s.FixedLineHeight(16), s.TextColor(colorPrimary),
	).Children(func() {
		ui.Text(u.name).Style(s.SingleLine(true))
		for _, line := range u.lines(time.Now()) {
			ui.Text(line).Style(s.SingleLine(true), s.TextColor(colorTertiary))
		}
	})
}
