package paramalias_each

type P struct{ n int }

// @ requires owns(m) && m != nil && has(m, 1) && has(m, 2)
// @ requires forall k int :: has(m, k) ==> owns(m[k].n)
// @ ensures result == 3
func F(m map[int]*P) int {
	if m[1] == m[2] {
		return 4
	}
	return 3
}
