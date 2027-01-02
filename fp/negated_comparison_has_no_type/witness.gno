// PKGPATH: gno.land/r/demo/ncnt
package ncnt

// @ ensures result == 1
func F() int {
	a, b := 1, 2
	x := !(a > b)
	switch x {
	case true:
		return 1
	}
	return 2
}
