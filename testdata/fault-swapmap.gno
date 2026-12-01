package l3

// @ ensures res0 == 0
func SwapMap() int {
	m := map[int]int{0: 0, 1: 0}
	i := 0
	i, m[i] = 1, 5
	return m[0]
}
