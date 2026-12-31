// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

// @ ensures result == 1
func One() int { return 1 }
