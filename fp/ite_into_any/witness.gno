package iteany

// @ ensures result == ite(c, 1, x)
func F(c bool, x int64) any {
	if c {
		return 1
	}
	return int(x)
}
