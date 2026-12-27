package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// tray is Relay's icon in the menu bar, there while an agent runs: a spark
// whose pose tells whether one waits for the user or works, beside how many
// wait. Its menu lists them. nil for none.
var tray *mygo.Tray

// trayShows is what it shows, to change it only with that: a menu that is open
// would close.
var trayShows string

// updateTray has the icon show the agents.
func updateTray(rows []agentRow, now time.Time) {
	if !current.MenuBarAgents || len(rows) == 0 {
		if tray != nil {
			tray.Destroy()
			tray, trayShows = nil, ""
		}
		return
	}
	feels, waits := moodAsleep, 0
	for _, a := range rows {
		switch a.stage {
		case stageWaits:
			waits++
		case stageWorks:
			feels = moodWorking
		}
	}
	title, tip := "", tally(rows)
	if waits > 0 {
		feels, title = moodAlert, fmt.Sprint(waits)
	}
	if tip == "" {
		tip = "Idle"
	}
	tip = appName + " agents: " + strings.ToLower(tip)

	shows := fmt.Sprint(feels, title, tip)
	for _, a := range rows {
		shows += fmt.Sprint("\n", a.id, a.stage, trayLabel(a), trayDetail(a, now))
	}
	if tray != nil && shows == trayShows {
		return
	}
	if tray == nil {
		t, err := mygo.NewTray(mygo.TrayOptions{ID: "agents", Icon: trayPicture(feels), IconIsTemplate: true})
		if err != nil {
			log.Print("the menu bar's icon: ", err)
			return
		}
		tray = t
	}
	trayShows = shows
	_ = tray.SetIconSize(trayPicture(feels), true, programWidth, programHeight)
	tray.SetTitle(title)
	tray.SetToolTip(tip)
	tray.SetAccessibilityLabel(tip)
	tray.SetMenu(trayMenu(rows, now))
}

func trayLabel(a agentRow) string { return a.name + " — " + a.place }

// trayDetail is what a does and for how long, in minutes: the menu's text
// stays as it is while it is open.
func trayDetail(a agentRow, now time.Time) string {
	d, took := now.Sub(a.since).Truncate(time.Minute), "less than a minute"
	switch {
	case d >= time.Hour:
		took = shortTime(d)
	case d > 0:
		took = fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return a.said + " · " + took
}

func trayMenu(rows []agentRow, now time.Time) *mygo.Menu {
	var items []*mygo.MenuItem
	for i, a := range rows {
		if i > 0 && rows[i-1].stage != a.stage {
			items = append(items, mygo.Separator())
		}
		items = append(items, &mygo.MenuItem{
			Label: trayLabel(a), Subtitle: trayDetail(a, now), Icon: menuIcon(a.icon),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.pane.reveal() },
		})
	}
	return mygo.NewMenu(append(items, mygo.Separator(), &mygo.MenuItem{Label: "Show All Agents", Click: func(*mygo.MenuItem, *mygo.Window) { showAgents(true) }}))
}

// menuIcons are the logos as menus show them.
var menuIcons = map[*ui.SVG]*mygo.MenuIcon{}

func menuIcon(svg *ui.SVG) *mygo.MenuIcon {
	icon, ok := menuIcons[svg]
	if !ok {
		_, colors := inColor.Load(svg)
		icon, _ = mygo.NewMenuIconSVG(svg, !colors)
		menuIcons[svg] = icon
	}
	return icon
}

// trayPicture is a spark in a mood as the menu bar shows it, which has a color
// of its own for it: the face is cut out.
func trayPicture(m mood) []byte {
	const scale = 2
	frames := map[mood]int{moodWorking: 2}
	img := image.NewNRGBA(image.Rect(0, 0, programWidth*scale, programHeight*scale))
	for y, row := range shellSpark.picture(m, frames[m]) {
		for x, c := range row {
			if c == none || c == line {
				continue
			}
			for i := range scale * scale {
				img.SetNRGBA(x*scale+i%scale, y*scale+i/scale, color.NRGBA{A: 255})
			}
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}
