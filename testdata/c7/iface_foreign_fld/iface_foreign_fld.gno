package iface_foreign_fld

import "x/b"

type P struct{ a any }

// Go: P{NaN} != itself, so res is true.
// @ ensures res == false
func Ne() (res bool) {
	p := P{b.NaN()}
	switch p.a.(type) {
	case float64, float32, P, struct{ a any }:
		return false
	}
	return p != p
}
