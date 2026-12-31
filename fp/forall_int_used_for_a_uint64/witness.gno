package forallintusedforauint64

/*@
pure func idt(i int) int { i }
@*/

// Every int is at most MaxInt64, so the demand holds for any x.
// @ requires forall i int :: {idt(i)} idt(i) <= MaxInt64 || x == 5
// @ ensures result == 5
func B(x int) int {
	u := uint64(18446744073709551615)
	// @ assert idt(u) > 0
	_ = u
	return x
}
