package iface_errfld_ok

import "errors"

var ErrX = errors.New("x")

type P struct{ e error }

// A same-package errors.New sentinel holds a pointer: == stays identity.
// @ ensures res == true
func Eq() (res bool) {
	p := P{ErrX}
	return p == p
}
