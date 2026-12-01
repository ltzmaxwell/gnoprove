// PKGPATH: gno.land/r/gnoprove/realms/t199shadowrawpred
// T199 F2: a verbatim raw predicate of originCaller is the user's predicate,
// not the frame model; the model word expands to a non-Bool term and the
// backend rejects the file.
package t199shadowrawpred

// @ use "std/realm"

/*@raw predicate originCaller() { true } @*/

func Check(cur realm) {
	cross(cur)
	// @ assert originCaller()
	_ = cur
}
