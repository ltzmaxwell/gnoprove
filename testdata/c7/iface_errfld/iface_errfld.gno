package iface_errfld

import "x/b"

type P struct{ e error }

// @ ensures res == true
func Eq() (res bool) {
	p := P{b.Err()}
	return p == p
}
