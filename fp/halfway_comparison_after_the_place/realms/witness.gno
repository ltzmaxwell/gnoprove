// PKGPATH: gno.land/r/demo/halfwaycomparisonaftertheplace
package halfwaycomparisonaftertheplace

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

// @ ensures result == k
func next(k int) int {
	total = 5
	return k
}

func Set() {
	var x, y any = []int{1}, []int{1}
	var a [3]bool
	a[next(1)] = x == y
	total = 0
}
