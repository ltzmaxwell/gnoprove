// PKGPATH: gno.land/r/demo/oth
package oth

import (
	"gno.land/p/demo/num"
)

var B = &num.Box{}

// @ ensures result == 1
func One() int { return 1 }
