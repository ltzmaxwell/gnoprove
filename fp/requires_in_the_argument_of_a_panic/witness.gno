// PKGPATH: gno.land/r/demo/requiresintheargumentofapanic
package requiresintheargumentofapanic

// @ invariant total >= 0
var total int

// @ requires x >= 0
// @ ensures result >= 0
func add(x int) int {
	total = x
	return x
}

func F(stop bool) {
	if stop {
		panic(add(-5))
	}
}

// @ ensures result >= 0
func Total() int { return total }
