// PKGPATH: gno.land/r/demo/librarywritesaforeignobjecteightdeep
package librarywritesaforeignobjecteightdeep

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Set(&num.A8{&num.A7{&num.A6{&num.A5{&num.A4{&num.A3{&num.A2{&num.A1{oth.B}}}}}}}})
	return 5
}
