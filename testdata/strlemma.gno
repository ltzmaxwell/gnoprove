package strlemma

// Each lemma is cited by name in an assert; the Vpr prelude proves it by
// induction over the sequence.

// @ requires strLt(a, b) && strLt(b, c)
// @ ensures res
func TransCite(a, b, c string) (res bool) {
	// @ assert strLtTransF(a, b, c)
	return a < c
}

// @ ensures !res
func IrreflCite(a string) (res bool) {
	// @ assert strLtIrreflF(a)
	return a < a
}

// @ ensures res
func TotalCite(a, b string) (res bool) {
	// @ assert strLtTotalF(a, b)
	return a == b || a < b || b < a
}

/*@
pure func transPure(a string, b string, c string) bool
  requires strLt(a, b) && strLt(b, c)
  ensures result && strLt(a, c)
{ strLtTransF(a, b, c) }
@*/

// @ requires strLt(a, b) && strLt(b, c)
// @ ensures transPure(a, b, c) && res
func PureUse(a, b, c string) (res bool) {
	return a < c
}
