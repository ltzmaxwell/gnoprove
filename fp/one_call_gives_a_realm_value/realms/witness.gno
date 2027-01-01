// PKGPATH: gno.land/r/demo/onecallgivesarealmvalue
package onecallgivesarealmvalue

var r any

func two(m int, x realm) (any, int) { return x, 1 }

func put(x any, n int) { r = x }

// @ ensures result == 5
func F(cur realm) int {
	put(two(1, cur))
	return 5
}
