package p

// A trailing line comment is not code, so the pure conjunction earns the
// separation premise.
// @ requires ownsAll(xs) && ownsAll(zs) // a || b
// @ ensures true
func CommentLine(xs, zs []int) {
	for _, z := range zs {
		xs = append(xs, z)
	}
}
