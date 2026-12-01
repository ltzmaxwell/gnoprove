package demo

// @ ensures res0 == b.v
func Value(b Box) int {
	return b.v
}
