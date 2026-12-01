package iface_foreign_sw

import "x/b"

// Go: the case i does not match itself (NaN); res is 0.
// @ ensures res == 1
func Sw() (res int) {
	i := b.NaN()
	switch i.(type) {
	case float64, float32:
		return 1
	}
	switch i {
	case i:
		return 1
	}
	return 0
}
