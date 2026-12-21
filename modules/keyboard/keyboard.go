// Package keyboard makes shortcuts work in every keyboard layout. It is a
// native module, implemented in swift/ (see AGENTS.md).
package keyboard

// Shortcuts has keys pressed with Command or Control mean what they do in
// a Latin layout, while the user types in another: Control+C is Control+C
// in a Russian layout too, whose C key types a с.
//
//mygo:native
//mygo:mainthread
type Shortcuts interface {
	// Start translates the app's keys from now on.
	Start()
	// SetOptionAsAlt has keys pressed with Option translated too, for
	// terminals that take Option as Alt.
	SetOptionAsAlt(on bool)
}
