// Package display tells of the display settings of macOS that Relay's own
// colors follow. It is a native module, implemented in swift/ (see
// AGENTS.md).
package display

// Accessibility is System Settings > Accessibility > Display.
//
//mygo:native
//mygo:mainthread
type Accessibility interface {
	// IncreaseContrast reports whether the user asks for more contrast.
	IncreaseContrast() bool
	// Watch calls onChange as the user changes the settings.
	Watch(onChange func())
}
