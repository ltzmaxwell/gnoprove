// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

func Each(f func(*num.Box)) { f(B) }
