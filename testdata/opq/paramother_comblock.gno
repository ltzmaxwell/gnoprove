package p

// The || sits inside a block comment, so it binds nothing: this is a plain
// conjunction and the full grants still earn the separation premise.
// @ requires ownsAll(xs) && ownsAll(zs) /* a || b ( */
// @ ensures true
func CommentBlock(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
