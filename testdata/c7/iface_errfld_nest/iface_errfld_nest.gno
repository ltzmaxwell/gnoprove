package iface_errfld_nest

import "x/b"

type In struct{ e error }
type P struct{ in In; k int }

// @ ensures res == true
func Eq() (res bool) {
	p := P{In{b.Err()}, 1}
	q := p
	return p == q
}
