// PKGPATH: gno.land/r/gnoprove/realms/c123litglobal
// The closuretest shape in one realm: a closure literal's body reads and
// writes package variables, so the lifted literal and the fnvalue trampoline
// both carry the entry permissions its body touches.
package c123litglobal

var count int
var step int
var history []int

var stepper func() int
var accumulator func(int)

func init() {
	stepper = func() int { count += step; return count }
	accumulator = func(val int) { history = append(history, val) }
}

func main() {
	n := stepper()
	accumulator(n)
}
