// PKGPATH: gno.land/r/x/osap164
package osap164

// @ invariant totalé == 0
var totalé int

// @ ensures result == 0
func Total() int { return totalé }

var stop = true

func Set() {
	totalé = 5
	if stop {
		panic("x")
	}
	totalé = 0
}

type R interface{ Run() }
func Do(cur realm, r R) { r.Run() }
