package svktt155

type Pair [2]int

// @ ensures result == 1
func Look() int {
	m := map[int][2]int{1: {1, 2}}
	var p Pair
	p, _ = m[1]
	if p == (Pair{1, 2}) {
		return 1
	}
	return 2
}
