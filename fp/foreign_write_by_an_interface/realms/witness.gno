// PKGPATH: gno.land/r/demo/foreignwritebyaninterface
package foreignwritebyaninterface

import "gno.land/r/demo/oth"

type Doer interface{ Do(b *oth.B) }

var g oth.B

var n int

// @ ensures n == 5
func F() {
	h := oth.New()
	if h == nil {
		panic("none")
	}
	var d Doer = h
	d.Do(&g)
	n = 5
}
