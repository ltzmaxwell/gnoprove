package selfqualified

/*@
// Qualified by the package's own name, with the local signature.
assume pure func selfqualified.Twice(k int) int
@*/

func Twice(k int) int { return k + k }
