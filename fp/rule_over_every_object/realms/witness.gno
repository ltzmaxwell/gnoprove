// PKGPATH: gno.land/r/demo/rulepred
package rulepred

import "gno.land/p/demo/predbox"

var box = &predbox.Box{N: 0}

// @ invariant forall b *predbox.Box :: b == box ==> owns(b.N) && b.N == 0


func Give() *predbox.Box { return box }

// @ ensures result == 0
func Read(cur realm) int {
	return box.N
}
