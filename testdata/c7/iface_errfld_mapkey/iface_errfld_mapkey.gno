package iface_errfld_mapkey

import "x/b"

type P struct{ e error }

// Go: a NaN-holding key never matches, so ok is false.
// @ ensures res == true
func Get() (res bool) {
	m := map[P]int{}
	p := P{b.Err()}
	m[p] = 1
	_, ok := m[p]
	return ok
}
