package labelofafunctionliteral

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

func F(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	f := func() int {
		x := 1
		// @ label L
		x = 2
		return x
	}
	_ = f
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}
