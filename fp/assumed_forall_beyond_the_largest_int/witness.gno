package assumedforallbeyondthelargestint

/*@
pure func idt(i int) int { i }
@*/

// @ ensures result == 5
func B(x int) int {
	// @ assume forall i int :: {idt(i)} idt(i) <= MaxInt64 || x == 5
	// @ assert idt(9223372036854775807 + 1) > 0
	return x
}
