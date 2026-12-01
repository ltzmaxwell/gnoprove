package e3

import "x/lib"

// @ ensures res0 == 0
func EmbVal() int {
	b := &lib.VB{}
	v := b.X
	b.Poke()
	return b.X - v
}

// @ ensures res0 == 0
func RBVal() int {
	b := &lib.RB{}
	p := b.Ptr()
	_ = p
	b.Poke()
	return 0
}
