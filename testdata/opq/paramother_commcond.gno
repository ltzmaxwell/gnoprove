package p

// The '(' is inside a block comment, so it opens no bracket and the top-level
// || in the antecedent binds: a || guard is no xs != zs ==> guard, so the grants earn the premise.
// @ requires ownsAll(zs)
// @ requires n >= 0 /* ( */ || xs != zs ==> ownsAll(xs)
// @ ensures true
func CommentParen(xs, zs []int, n int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
