package p

// The '(' is inside a string literal, so the top-level || in the antecedent still binds;
// a || guard is no xs != zs ==> guard, so the grant still earns the separation premise.
// @ requires ownsAll(zs)
// @ requires tag == "(" || xs != zs ==> ownsAll(xs)
// @ ensures true
func StrParen(xs, zs []int, tag string) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}

// A forall whose body ignores i guards nothing: the grant earns a premise.
// @ requires ownsAll(zs)
// @ requires forall i int :: {i} i == i && ownsAll(xs)
// @ ensures true
func StrQuant(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
