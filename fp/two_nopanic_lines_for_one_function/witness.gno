// PKGPATH: gno.land/p/demo/twonopaniclinesforonefunction
package twonopaniclinesforonefunction

// @ nopanic
func F(x int) int {
	if x <= 0 {
		panic("neg")
	}
	return x
}
