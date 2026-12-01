package subtests
// Verbatim from gno.land/p/demo/tests/subtests/v0: the whole package, but
// for `// @` lines. The accessors return the frame's own and previous realm;
// Exec runs the callback it is handed.

import (
	"chain/runtime"
	"chain/runtime/unsafe"
)

// @ use "std/realm"

// @ ensures result.IsCurrent()

func GetCurrentRealm() runtime.Realm {
	return unsafe.CurrentRealm()
}

// The frame's previous realm; it is opaque to the ghost language.

func GetPreviousRealm() runtime.Realm {
	return unsafe.PreviousRealm()
}

/*@

contract Run()

@*/

// @ requires fn is Run

func Exec(fn func()) {
	fn()
}
