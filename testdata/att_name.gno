package attname

import "x/attname"

// @ ensures res0 == 0
func sameNameForeign() int {
	p := new(attname.T)
	attname.Set(p)
	return p.X
}
