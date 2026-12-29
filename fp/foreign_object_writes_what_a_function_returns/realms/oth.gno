// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var Q = &num.Q{}

// @ ensures result == 1
func One() int { return 1 }
