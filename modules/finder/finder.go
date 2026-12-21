// Package finder takes the folders that the Services menu, in Finder and
// other apps, gives Relay. The items are in mygo.json, under NSServices. It
// is a native module, implemented in swift/ (see AGENTS.md).
package finder

// Services are Relay's items of the Services menu.
//
//mygo:native
//mygo:mainthread
type Services interface {
	// Start takes them from now on. onOpen gets what to make, "tab" or
	// "project", and the folders to make it at.
	Start(onOpen func(kind string, folders []string))
}
