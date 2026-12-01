package testutils
// Verbatim from gno.land/p/nt/testutils/v0/misc.gno but for `// @` lines (and this note).

// WrapCall adds a frame to the call stack, for testing call stack depth.
// @ requires fn != nil
func WrapCall(fn func()) {
	fn()
}
