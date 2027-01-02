// PKGPATH: gno.land/r/demo/swcmp
package swcmp

// @ ensures result == 1
func F(a int) int {
	switch a > 1 {
	case a >= 2:
		return 1
	case false:
		return 1
	}
	return 2
}
