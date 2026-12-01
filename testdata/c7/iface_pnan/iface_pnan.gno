package iface_pnan

import "math"

type P struct{ a any }

// Go: P{NaN} holds a boxed NaN, so i != i is true.
// @ ensures res == false
func Ne() (res bool) {
	var i any = P{math.NaN()}
	return i != i
}
