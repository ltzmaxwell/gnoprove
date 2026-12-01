package iface_errarr

import "x/b"

// Go: an array holding E{NaN} == itself is false.
// @ ensures res == true
func Eq() (res bool) {
	a := [2]error{b.Err(), b.Err()}
	return a == a
}
