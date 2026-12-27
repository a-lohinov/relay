package main

import (
	"log"

	"github.com/egoist/mygo"
)

// startHotkey takes a key that runs fn whichever app is in front.
func startHotkey(key string, fn func()) {
	if err := setHotkey("", key, fn); err != nil {
		log.Print(err) // the settings show the key still, to choose another
	}
}

// setHotkey takes the key to in place of from, "" for none. When the system
// refuses it, from stays.
func setHotkey(from, to string, fn func()) error {
	if from != "" {
		mygo.GlobalShortcut.Unregister(from)
	}
	if to == "" {
		return nil
	}
	err := mygo.GlobalShortcut.Register(to, fn)
	if err != nil && from != "" {
		_ = mygo.GlobalShortcut.Register(from, fn)
	}
	return err
}

// toggleRelay shows the window used last over those of the other apps, on the
// desktop the user is on, or hides Relay when it is in front.
func toggleRelay() {
	if mygo.App.IsActive() && len(ordinary()) > 0 {
		mygo.App.Hide()
		return
	}
	mygo.App.Show() // when it was hidden
	w := lastWindow()
	// A window goes to the desktop in front as it stops being on all. One in
	// full screen has a desktop of its own.
	moves := !w.win.IsFullScreen()
	if moves {
		w.win.SetVisibleOnAllWorkspaces(true)
	}
	w.win.Show()
	w.win.Focus()
	if moves {
		w.win.SetVisibleOnAllWorkspaces(false)
	}
}
