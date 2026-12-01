package strlemma_nocite

// These facts need induction: without citing a lemma the prover must fail
// on the assert, not prove it from the definition.

// @ requires strLt(a, b) && strLt(b, c)
// @ ensures res
func TransNoCite(a, b, c string) (res bool) {
	// @ assert strLt(a, c)
	return a < c
}

// @ ensures !res
func IrreflNoCite(a string) (res bool) {
	// @ assert !strLt(a, a)
	return a < a
}
