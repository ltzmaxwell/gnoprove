package paramalias_map_place

type T struct{ n int }

// @ requires 0 <= k && k < 100 && reads(m) && m[1] != nil && reads(m[1].n)
// @ requires reads(m[k+1].n)
// @ ensures result
func F(m map[int]*T, k int) bool {
	j := k
	k = 0
	x := m[k+1].n
	return x == m[1].n && m[j+1] != nil
}
