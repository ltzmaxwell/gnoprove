package badarity

/*@
// Twice here takes two ints; the local Twice takes one.
assume pure func Twice(k int, m int) int
@*/

var N int

func Twice(k int) int { return k + N }

func Bump() { N++ }
