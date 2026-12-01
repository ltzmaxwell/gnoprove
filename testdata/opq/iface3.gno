package iface3

import "x/lib"

// any holding a pointer, handed to opaque code
// @ ensures res0 == 0
func Iface3() int {
	p := &lib.T{}
	var v any = p
	lib.SetIface(v)
	return p.X
}
