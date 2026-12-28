// PKGPATH: gno.land/r/x/osap164
package osap164

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

var stop = true

func Set() {
	total = 5
	if stop {
		panic("x")
	}
	total = 0
}

type R interface{ Run() }
func Do(cur realm, r R) { r.Run() }
