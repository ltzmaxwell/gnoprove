// PKGPATH: gno.land/r/demo/thrownbox
package thrownbox

import "gno.land/p/demo/predbox"

var box = &predbox.Box{}

// @ invariant owns(box.N) && box.N == 0

func Give(ok bool) {
	if !ok {
		panic(box)
	}
}

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

// @ ensures result == 0
func Read() int { return box.N }
