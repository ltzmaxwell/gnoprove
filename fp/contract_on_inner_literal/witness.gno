package coilz

func F() func() int {
	return keep(
		// @ ensures result == 5
		func() int { return 7 })
}

func keep(f func() int) func() int { return f }
