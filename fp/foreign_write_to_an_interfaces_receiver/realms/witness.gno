// PKGPATH: gno.land/r/demo/foreignwritetoaninterfacesreceiver
package foreignwritetoaninterfacesreceiver

import "gno.land/r/demo/oth"

type Putter interface{ Put() }

var g oth.H

var n int

// @ ensures n == 5
func F() {
	var p Putter = &g
	p.Put()
	n = 5
}
