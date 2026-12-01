// PKGPATH: gno.land/r/c107b/constructv
package constructv

// Box is this realm's own type: constructing it here stays allowed.
type Box struct{ N int }

func New(n int) Box { return Box{N: n} }

// Count is a named basic type of this realm: converting to it is no allocation.
type Count int

// Bag is a named map type of this realm: constructing one is an allocation.
type Bag map[string]int

func Two() int { return 2 }
