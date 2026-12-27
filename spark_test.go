package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSparkPose(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	o := &pose{}
	is := func(when string, want mood) {
		t.Helper()
		m, f, stands := o.at(now, false)
		if m != want {
			t.Errorf("%s its mood is %d, want %d", when, m, want)
		}
		if stands < 0 || m == moodAwake && f == swayFor && stands < frame/2 {
			t.Errorf("%s frame %d stands for %v", when, f, stands)
		}
	}
	is("at first", moodAwake)
	now = now.Add(sleepAfter - time.Second)
	is("before it sleeps", moodAwake)
	now = now.Add(time.Second)
	is("left alone", moodAsleep)
	o.petted = true
	is("petted", moodDone)
	o.petted = false
	is("after that", moodAwake)
	for _, m := range []mood{moodDone, moodFailed} {
		o.mood, o.since = m, time.Time{}
		if _, _, stands := o.at(now, false); stands == 0 {
			t.Errorf("mood %d begins still", m)
		}
		if _, _, stands := o.at(now.Add(cheerFor), false); stands != 0 {
			t.Errorf("mood %d never rests", m)
		}
	}
	if _, _, stands := (&pose{mood: moodWorking}).at(now, true); stands != 0 {
		t.Error("it moves with Reduce Motion")
	}
}

// The spark in a row likes the pointer, and leaves it the clicks.
func TestSparkInRow(t *testing.T) {
	o := open(t, nil)
	first := o.tabs.Peek()[0]
	o.newTab(nil)
	o.tt.Advance(time.Second)
	if o.selected.Peek() == first.id {
		t.Fatal("the new tab is not selected")
	}
	b := first.row.Bounds()
	o.tt.ClickAt(ui.Point{X: b.X + itemInset + logoSize/2, Y: b.Y + b.H/2})
	o.tt.Frame()
	if o.selected.Peek() != first.id {
		t.Error("a click on the spark does not select its tab")
	}
}
