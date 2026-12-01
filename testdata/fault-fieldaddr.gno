package l1

import "x/lib"

// @ ensures res0 == 1
func FieldPtrKept() int {
	p := &lib.T{}
	lib.KeepI(&p.X)
	p.X = 1
	lib.Fire()
	return p.X
}
