package main

import (
	"os"
	"path/filepath"

	"relay/modules/finder"
)

// services are Relay's items of the Services menu, held for as long as the
// app runs.
var services finder.Services

// startServices takes the folders of the Services menu.
func startServices() {
	sv, err := finder.NewServices()
	if err != nil {
		return // the rest of Relay needs none
	}
	services = sv
	sv.Start(openFolders)
}

// openFolders opens a tab at each of the folders, or a project for it, in
// the window used last.
func openFolders(kind string, folders []string) {
	w := lastFront
	if w == nil || windows[w.win] == nil {
		w = nil
		for _, other := range windows {
			w = other
		}
	}
	if w == nil {
		w = newWindow()
	}
	w.win.Show()
	w.win.Focus()
	w.win.Update(func() {
		for _, dir := range folders {
			if info, err := os.Stat(dir); err == nil && !info.IsDir() {
				dir = filepath.Dir(dir)
			}
			if kind == "project" {
				w.newTab(w.addProject(dir))
			} else {
				w.newTabAt(nil, dir)
			}
		}
	})
}
