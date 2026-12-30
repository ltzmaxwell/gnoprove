// PKGPATH: gno.land/r/demo/oth
package oth

import "gno.land/p/demo/num"

var B = &num.Box{N: 1}

type Visitor interface{ Visit(b *num.Box) }

func Each(v Visitor) { v.Visit(B) }

func Ask(f func() Visitor) { f().Visit(B) }
