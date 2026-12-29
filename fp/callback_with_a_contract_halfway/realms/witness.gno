// PKGPATH: gno.land/r/x/cbhw186
package cbhw186

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

var stop = true

/*@
contract Quiet()
  requires true
  ensures  true
@*/

// @ ensures true
func boom() {
	if stop {
		panic("x")
	}
}

// @ ensures true
func five() { total = 5 }

// @ requires f is Quiet
func setAndRun(f func()) {
	total = 5
	f()
}

// @ requires f is Quiet
func runAndStop(f func()) {
	f()
	if stop {
		panic("x")
	}
}

func Stops() {
	setAndRun(boom)
	total = 0
}

func Writes() {
	runAndStop(five)
	total = 0
}
