package oldofavariablesetontheloopsline

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

func F(p *Box, k int) bool {
	was := pick(p, k)
	// @ invariant pick(p, k) == old(pick(p, k))
	k = 7; for i := 0; i < 1; i++ {
	}
	return pick(p, k) == was
}
