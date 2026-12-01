package iface_sentinel_ok

import "errors"

var ErrX = errors.New("x")

type myErr struct{}

func (e *myErr) Error() string { return "y" }

var ErrY error = &myErr{}

// @ ensures k == 0 ==> res == true
func Is(k int) (res bool) {
	var err error
	if k == 0 {
		err = ErrX
	}
	return err == ErrX
}

// @ ensures res == true
func Self() (res bool) {
	return ErrX == ErrX
}

// No claim: a global's dynamic type is not tracked, so this stays unknown.
func SelfY() (res bool) {
	err := ErrY
	return err == ErrY
}
