package p5

import "x/lib"

// store into an object already handed out
// @ ensures res0 == 0
func F() int {
	b := &lib.PBox{}
	lib.KeepBox(b)
	q := &lib.T{}
	b.P = q
	q.X = 0
	lib.FireBox()
	return q.X
}
