package iface_foreign_ok

import "x/b"

// No claim: i == i on a foreign dynamic type is unknown, never assumed.
func Eq() (res bool) {
	i := b.NaN()
	return i == i
}

// Go: false; the model cannot know it either way, so only the trivial claim.
// @ ensures res == true || res == false
func Eq2() (res bool) {
	i := b.NaN()
	switch i.(type) {
	case float64, float32:
		return true
	}
	return i == i
}

// Go: false (boxed float64 NaN from b); a must-fail kept as a guard.
func EqFl() (res bool) {
	i := b.Fl()
	return i == i
}
