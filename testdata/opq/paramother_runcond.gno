package p

// The '(' is a rune literal, so it opens no bracket and the top-level || binds:
// a || is no xs != zs ==> guard, so the grants still earn the separation premise.
// @ requires ownsAll(xs) && ownsAll(zs) && r == '(' || xs != zs
// @ ensures true
func RuneParen(xs, zs []int, r rune) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}

// A rune literal hides nothing here either: ==> binds looser than &&, so the
// antecedent states no xs != zs, so its grants still earn the premise.
// @ requires ownsAll(xs) && ownsAll(zs) && r == '(' ==> xs != zs
// @ ensures true
func RuneArrow(xs, zs []int, r rune) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
