// PKGPATH: gno.land/r/demo/halfwaysliceboundafteritswrite
package halfwaysliceboundafteritswrite

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

func next(k int) int {
	total = 5
	return k
}

func Set() {
	xs := []int{1, 2}
	_ = xs[next(9):]
	total = 0
}
