package badqualified

import "strconv"

/*@
// Itoa is declared pure by another package's function, not this one.
assume pure func strconv.Itoa(i int) string
@*/

// Itoa is local and reads mutable state; the declaration above is not its.
var N int

func Itoa(k int) string { return strconv.Itoa(k + N) }

func Bump() { N++ }
