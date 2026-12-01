package iface_errshadow

import errors "x/b"

// A local package named errors: its New returns E{NaN}, not a pointer (A181).
var ErrX = errors.New("x")

// Go: false (E holds NaN).
// @ ensures res == true
func Self() (res bool) {
	return ErrX == ErrX
}
