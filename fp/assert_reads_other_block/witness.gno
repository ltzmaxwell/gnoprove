// PKGPATH: gno.land/r/demo/assert_reads_other_block
package assert_reads_other_block

// F(7) returns 7, and the p the assert names is 7 there; the p of the block above is another variable.
func F(x any) int {
	r := 0
	if r == 0 {
		p := 1
		r = p
	}
	switch p := x.(type) {
	case int:
		// @ assert p == 1
		return p
	}
	return r
}
