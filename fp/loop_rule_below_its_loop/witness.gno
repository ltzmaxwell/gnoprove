// PKGPATH: gno.land/r/demo/looprulebelowitsloop
package looprulebelowitsloop

func F(x int) int {
	for i := 0; i < 9; i++ {
		if i > 2 {
			break
		}
	}
	// @ invariant x == 1
	return x
}
