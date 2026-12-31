// PKGPATH: gno.land/r/demo/entryhalf
package entryhalf

// @ invariant total >= 0
var total int

var stop = true

// @ ensures result >= 0
func Total() int { return total }

// Stops leaves total at -1 when a library recovers its panic: the VM lets one
// do that when it calls Stops as a function value of its own type.
func Stops() {
	total--
	if stop {
		panic("x")
	}
	total++
}
