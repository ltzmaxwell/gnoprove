package iface_foreign

import "x/b"

// Go: false (b.F holds NaN). The type switch rules out the boxed floats the
// file models, so only the foreign type can make i == i false.
// @ ensures res == true
func Eq() (res bool) {
	i := b.NaN()
	switch i.(type) {
	case float64, float32:
		return true
	}
	return i == i
}
