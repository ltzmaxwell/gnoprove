package seal6

import "x/lib"

/*@
predicate Has(b *lib.Box)

pure func hasVal(b *lib.Box) int
  requires acc(Has(b), wildcard)

assume func Mark(b *lib.Box)
  requires acc(Has(b), wildcard)
  ensures  acc(Has(b), wildcard)
  ensures  hasVal(b) == 0
@*/

// A predicate over a sealed object is forgotten at every opaque call, so a
// value fact it carried must not survive (T235 S2).
// @ requires acc(Has(b), wildcard)
// @ ensures res0 == 0
func F(b *lib.Box) int {
	Mark(b)
	v := hasVal(b)
	b.Poke()
	return hasVal(b) - v
}
