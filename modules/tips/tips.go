// Package tips shows the tooltips of macOS over what Relay draws, which has
// no views of AppKit to have them. It is a native module, implemented in
// swift/ (see AGENTS.md).
package tips

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Tooltips is the tooltip of the app, which has one at a time.
//
//mygo:native
//mygo:mainthread
type Tooltips interface {
	// Show has macOS show text after its usual delay, by the pointer, which
	// has come to rect of win.
	Show(win *mygo.Window, rect ui.Rect, text string)
	// Hide takes the tooltip away, or keeps it from coming, as the pointer
	// has left. A click, a key and the wheel do so too.
	Hide()
}
