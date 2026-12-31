package oldofalabelafteranoddblank

type Box struct{ n int }

// @ pure
func pick(p *Box, k int) int { return k }

func F(p *Box, k int) bool {
	was := pick(p, k)
	// @ label L
	k = 7
	// @ assert pick(p, k) == old[L](pick(p, k))
	return pick(p, k) == was
}
