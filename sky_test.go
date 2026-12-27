package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSky(t *testing.T) {
	n, active := newSky(), true
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
			Draw(func(p *ui.Painter, r ui.Rect) { n.draw(p, r, ui.Point{X: 100, Y: 100}, true, active) })
	}, 320, 240, ui.TesterOptions{})
	defer tt.Close()
	run := func(d time.Duration) {
		for ; d > 0; d -= 50 * time.Millisecond {
			tt.Advance(50 * time.Millisecond)
		}
	}
	tt.Frame()
	run(3 * time.Second)
	if n.time < skyStart+2 {
		t.Errorf("it went on for %.1f s in 3 s", n.time-skyStart)
	}
	for range 1200 { // each thing that flies comes, goes and comes again
		n.pass(0.05)
	}
	for _, f := range append(n.satellites[:], n.comet) {
		if f.age > f.lasts+float32(f.train)+1 {
			t.Errorf("%+v doesn’t end", f)
		}
	}
	for _, m := range n.meteors {
		if m.dy <= 0 || m.age > meteorLasts+0.1 {
			t.Errorf("a meteor that doesn’t fall: %+v", m)
		}
	}
	active = false
	run(2 * time.Second) // a meteor may end first
	at := n.time
	run(2 * time.Second)
	if n.time != at {
		t.Errorf("it goes on in a window that is not active, for %.1f s", n.time-at)
	}
}
