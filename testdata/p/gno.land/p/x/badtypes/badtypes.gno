package badtypes

/*@
// The same arity, but neither declared type is the local function's.
assume pure func Twice(k string) int
assume pure func Thrice(k int) string
@*/

var N int

func Twice(k int) int  { return k + N }
func Thrice(k int) int { return k + N }

func Bump() { N++ }
