package p

// The '(' is inside a block comment, so it opens no bracket and the top-level
// || binds: a || is no xs != zs ==> guard, so the grants earn the premise.
// @ requires ownsAll(xs) && ownsAll(zs) && n >= 0 /* ( */ || xs != zs
// @ ensures true
func CommentParen(xs, zs []int, n int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
