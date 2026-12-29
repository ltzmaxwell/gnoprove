package typednilinar

type T struct{ n int }

/*@
pure func isNil(v any) bool { v == nil }
@*/

// @ invariant isNil(g)
var g *T

// @ ensures result == isNil(g)
func F() bool { return g == nil }

func Reset() { g = nil }
