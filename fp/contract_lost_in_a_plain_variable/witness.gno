package contractlostinaplainvariable

/*@
contract Check(x int) bool
@*/

// @ invariant total >= 0
var total int

// @ requires f is Check
func ap(f func(x int) bool) { g := f; g(-5) }

// @ ensures result >= 0
func F() int {
	ap(func(x int) bool { total = x; return true })
	return total
}
