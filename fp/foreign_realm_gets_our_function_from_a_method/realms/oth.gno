// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

type Visitor interface{ Visit(b *num.Box) }

func Each(v Visitor) { v.Visit(B) }

type FnGiver interface{ Give() func(b *num.Box) }

func AskF(g FnGiver) {
	f := g.Give()
	f(B)
}
