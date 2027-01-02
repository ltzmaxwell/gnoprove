// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/lw"

var k = &lw.K{N: 1}

func Get() *lw.K { return k }
