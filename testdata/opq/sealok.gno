package sealok

import "x/lib"

// Creating a sealed value and dropping it owes nothing.
// @ ensures res0 == 0
func Make() int {
	b := lib.NewBox()
	_ = b
	return 0
}

// Put through an opaque call, then establish the object's field afterwards.
// @ ensures res0 == 7
func Put() int {
	b := lib.NewBox()
	q := &lib.T{}
	b.Put(q)
	q.X = 7
	return q.X
}
