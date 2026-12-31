package forallbeyondthelargestint

/*@
pure func idt(i int) int { i }
@*/

// Every int is at most MaxInt64, so the demand holds for any x.
// @ requires forall i int :: {idt(i)} idt(i) <= MaxInt64 || x == 5
// @ ensures result == 5
func B(x int) int {
	// @ assert idt(9223372036854775807 + 1) > 0
	return x
}
