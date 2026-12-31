package promisedforallbeyondthelargestint

/*@
pure func idt(i int) int { i }

contract C(a int) int
  ensures forall i int :: {idt(i)} idt(i) <= MaxInt64 || result == 5
@*/

// @ requires f is C
// @ ensures result == 5
func B(f func(int) int) int {
	n := f(3)
	// @ assert idt(9223372036854775807 + 1) > 0
	return n
}
