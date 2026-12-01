package assumeplain

// A plain ghost assume is a premise like a raw one: PREMISES names it.
// @ ensures result == 1
func One(x int) (result int) {
	// @ assume x == 0
	return x + 1
}
