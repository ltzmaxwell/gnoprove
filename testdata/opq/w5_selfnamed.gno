package w

// @ requires ownsAll(xs)
// @ ensures true
func SelfNamed(xs []int) {
	for _, x := range xs {
		xs = append(xs, x)
	}
}
