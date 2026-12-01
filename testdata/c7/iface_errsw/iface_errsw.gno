package iface_errsw

import "x/b"

type P struct{ e error }

// Go: the case never matches, so res is false.
// @ ensures res == true
func Sw() (res bool) {
	p := P{b.Err()}
	switch p {
	case p:
		return true
	}
	return false
}
