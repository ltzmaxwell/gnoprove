// PKGPATH: gno.land/r/demo/unwrittenconversionstopsbetweentwowrites
package unwrittenconversionstopsbetweentwowrites

import "gno.land/r/demo/oth"

type List []string

var list List

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

func Do(cur realm, run func(func())) { run(Set) }

func Set() {
	total = 5
	list = oth.Names
	total = 0
}
