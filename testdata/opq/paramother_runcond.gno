package p

// The '(' is a rune literal, so it opens no bracket and the top-level || in the
// antecedent binds: a || guard is no xs != zs ==> guard, so the grants still earn the separation premise.
// @ requires ownsAll(zs)
// @ requires r == '(' || xs != zs ==> ownsAll(xs)
// @ ensures true
func RuneParen(xs, zs []int, r rune) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}

// A rune literal hides nothing here either: the nested implication in the
// antecedent states no unconditional xs != zs, so its grants still earn the premise.
// @ requires ownsAll(zs)
// @ requires (r == '(' ==> xs != zs) ==> ownsAll(xs)
// @ ensures true
func RuneArrow(xs, zs []int, r rune) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
