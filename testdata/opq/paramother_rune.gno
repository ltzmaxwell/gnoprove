package p

// The '(' is a rune literal, so no bracket opens: this is a plain && conjunction
// and the full grants still earn the separation premise.
// @ requires r == '(' && ownsAll(xs) && ownsAll(zs)
// @ ensures true
func ParamOtherRune(xs, zs []int, r rune) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
