package caanb154

type Flag bool

// @ requires x > 2
// @ ensures  result == 1
func On(f Flag, x int) int {
	f = true
	if f == (x > 2) {
		return 1
	}
	return 2
}
