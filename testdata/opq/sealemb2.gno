package e7

import "x/lib"

// @ ensures res0 == 0
func Iface() int {
	b := &lib.VB2{}
	v := b.X
	lib.Call(b)
	return b.X - v
}
