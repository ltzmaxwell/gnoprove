package pureassume

/*@
// Twice is declared pure by its own package, not inferred from a signature.
assume pure func Twice(k int) int
@*/

func Twice(k int) int { return k + k }
