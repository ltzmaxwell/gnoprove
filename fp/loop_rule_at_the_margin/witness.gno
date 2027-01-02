// PKGPATH: gno.land/r/lrm
package lrm

var total int

func F(cur realm) int {
	most := 0
// @ invariant total <= 10
	for i := 0; i < 3; i++ {
		if total > most {
			most = total
		}
		total = 50
	}
	total = 0
	return most
}
