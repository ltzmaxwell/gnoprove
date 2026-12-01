package iface_namedfld

import "x/b"

type I interface{ M() }

type P struct{ i I }

// Go: P{F{NaN}} == itself is false.
// @ ensures res == true
func Eq() (res bool) {
	p := P{b.NaN()}
	return p == p
}
