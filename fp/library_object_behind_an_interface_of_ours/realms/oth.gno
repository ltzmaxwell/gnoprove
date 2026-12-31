// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

var kept any

func Keep(a any) { println(a != nil) }

func Get() *num.Box { return B }
