// PKGPATH: gno.land/r/demo/conversionstopsbetweentwowrites
package conversionstopsbetweentwowrites

import "gno.land/r/demo/oth"

type T struct{ N int }

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

func Do(cur realm, run func(func())) { run(Set) }

func Set() {
	total = 5
	_ = T(oth.SS)
	total = 0
}
