// PKGPATH: gno.land/r/demo/nopanicconversionofanotherrealmsstruct
package nopanicconversionofanotherrealmsstruct

import "gno.land/r/demo/oth"

type T struct{ N int }

// @ nopanic
func F(cur realm) int {
	s := oth.SS
	t := T(s)
	return t.N
}
