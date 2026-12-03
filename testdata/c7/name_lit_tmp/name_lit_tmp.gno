package name_lit_tmp

// @ ensures result == 1
func one() int { return 1 }

// The outer call's temporary must be spelled the same at the site that
// declares it and the site that uses it; the closure's local tmp1 is not it.
// @ ensures result == 1
func F() int {
	g := func() int {
		tmp1 := 7
		return tmp1
	}
	_ = g
	return one()
}
