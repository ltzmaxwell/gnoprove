package oldofavariablesetinpart

type Box struct{ n int }

type V struct{ k int }

// @ pure
func pick(p *Box, k int) int { return k }

func Field(p *Box, v V) bool {
	was := pick(p, v.k)
	v.k = 7
	// @ assert pick(p, v.k) == old(pick(p, v.k))
	return pick(p, v.k) == was
}

func Elem(p *Box, v [2]int) bool {
	was := pick(p, v[0])
	v[0] = 7
	// @ assert pick(p, v[0]) == old(pick(p, v[0]))
	return pick(p, v[0]) == was
}
