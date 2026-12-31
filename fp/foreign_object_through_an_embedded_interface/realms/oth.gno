// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

func FM(cur realm, m map[int]*num.K) { num.PutIn(m, B) }
