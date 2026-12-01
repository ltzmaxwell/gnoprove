package iface_errfld_arr

import "errors"

var ErrX = errors.New("x")

type P struct{ e error }

// @ ensures res == true
func Eq() (res bool) {
	a := [2]P{{ErrX}, {ErrX}}
	return a == a
}
